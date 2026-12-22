package generator

import (
	"bytes"
	"fmt"
	"go/types"
	"strings"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/ir"
)

// parametersPkgPath is the runtime package generated containers depend on.
const parametersPkgPath = "github.com/gendi-org/gendi/parameters"

// ContainerRenderer contains tools for rendering generated code.
type ContainerRenderer struct {
	importManager  *ImportManager
	identGenerator *IdentGenerator
	getterRegistry *GetterRegistry
	inliner        Inliner
	containerName  string
	receiver       string
	errName        string
	zeroName       string
}

func NewContainerRenderer(
	imports *ImportManager,
	ident *IdentGenerator,
	getters *GetterRegistry,
	inliner Inliner,
	containerName string,
) *ContainerRenderer {
	return &ContainerRenderer{
		importManager:  imports,
		identGenerator: ident,
		getterRegistry: getters,
		inliner:        inliner,
		containerName:  containerName,
	}
}

func (r *ContainerRenderer) variable(prefix, id string) string {
	return r.importManager.localName(r.identGenerator.Var(prefix, id))
}

func (r *ContainerRenderer) methodSignature(name, result string) string {
	return fmt.Sprintf("func (%s *%s) %s() (%s, error)", r.receiver, r.containerName, name, result)
}

func (r *ContainerRenderer) call(method string) string {
	return r.receiver + "." + method + "()"
}

func (r *ContainerRenderer) assignNames(ctx *GenContext) error {
	if err := r.getterRegistry.Assign(ctx.orderedServiceIDs, ctx.services); err != nil {
		return err
	}

	for id := range ctx.services {
		ctx.services[id].privateGetterName = r.getterRegistry.PrivateService(id)
	}

	return nil
}

func (r *ContainerRenderer) renderContainerStruct(b *bytes.Buffer, ctx *GenContext, hasParams bool) error {
	syncPkg := r.importManager.pkgAlias("sync", "sync")
	paramsPkg := r.importManager.pkgAlias(parametersPkgPath, "parameters")
	fmt.Fprintf(b, "type %s struct {\n", r.containerName)
	fmt.Fprintf(b, "\tmu %s.Mutex\n", syncPkg)
	fmt.Fprintf(b, "\tparamsResolver *%s.Resolver\n", paramsPkg)
	fmt.Fprintf(b, "\tonMustCallFailed func(serviceName string, err error)\n")

	for _, id := range ctx.orderedServiceIDs {
		svc := ctx.services[id]
		if svc.IsAlias() || !svc.shared {
			continue
		}
		resType := svc.GetterType()
		fmt.Fprintf(b, "\t%s %s\n", r.identGenerator.Field(svc.id), r.importManager.typeString(resType))
		if !isNilable(resType) {
			fmt.Fprintf(b, "\t%sInit bool\n", r.identGenerator.Field(svc.id))
		}
	}
	b.WriteString("}\n\n")

	// ContainerOption type
	fmt.Fprintf(b, "type %sOption func(*%s)\n\n", r.containerName, r.containerName)

	// With<Container>ErrorHandler function
	fmt.Fprintf(b, "func %s(handler func(serviceName string, err error)) %sOption {\n", withErrorHandlerName(r.containerName), r.containerName)
	fmt.Fprintf(b, "\treturn func(c *%s) {\n", r.containerName)
	fmt.Fprintf(b, "\t\tc.onMustCallFailed = handler\n")
	fmt.Fprintf(b, "\t}\n")
	fmt.Fprintf(b, "}\n\n")

	// With<Container>ParameterCaster function
	fmt.Fprintf(b, "func %s(caster %s.Caster) %sOption {\n", withParameterCasterName(r.containerName), paramsPkg, r.containerName)
	fmt.Fprintf(b, "\treturn func(c *%s) {\n", r.containerName)
	fmt.Fprintf(b, "\t\tc.paramsResolver = c.paramsResolver.WithCaster(caster)\n")
	fmt.Fprintf(b, "\t}\n")
	fmt.Fprintf(b, "}\n\n")

	// NewContainer constructor with options
	fmt.Fprintf(b, "func New%s(params %s.Provider, opts ...%sOption) *%s {\n", r.containerName, paramsPkg, r.containerName, r.containerName)
	fmt.Fprintf(b, "\tif params == nil {\n")

	if hasParams {
		fmt.Fprintf(b, "\t\tparams = %s\n", defaultParametersName(r.containerName))
	} else {
		fmt.Fprintf(b, "\t\tparams = %s.ProviderNullInstance\n", paramsPkg)
	}

	fmt.Fprintf(b, "\t}\n")
	fmt.Fprintf(b, "\tc := &%s{\n", r.containerName)
	fmt.Fprintf(b, "\t\tparamsResolver: %s.NewResolver(params, %s.StandardCaster{}),\n", paramsPkg, paramsPkg)
	fmt.Fprintf(b, "\t\tonMustCallFailed: func(string, error) {},\n")
	fmt.Fprintf(b, "\t}\n")
	fmt.Fprintf(b, "\tfor _, opt := range opts {\n")
	fmt.Fprintf(b, "\t\topt(c)\n")
	fmt.Fprintf(b, "\t}\n")
	fmt.Fprintf(b, "\treturn c\n")
	b.WriteString("}\n\n")

	return nil
}

func (r *ContainerRenderer) renderBuildFunctions(b *bytes.Buffer, ctx *GenContext) error {
	// Render build functions for each service
	for _, id := range ctx.orderedServiceIDs {
		svc := ctx.services[id]
		if svc.IsAlias() {
			continue
		}
		if err := r.renderBuild(b, ctx, svc); err != nil {
			return err
		}
	}
	return nil
}

func (r *ContainerRenderer) renderGetterFunctions(b *bytes.Buffer, ctx *GenContext) error {
	// Render private getters (includes desugared tag services)
	for _, id := range ctx.orderedServiceIDs {
		svc := ctx.services[id]
		if err := r.renderPrivateGetter(b, ctx, svc); err != nil {
			return err
		}
	}

	// Render public getters and Must* methods
	for _, id := range ctx.orderedServiceIDs {
		svc := ctx.services[id]
		if !svc.public {
			continue
		}
		if err := r.renderGetter(b, ctx, svc); err != nil {
			return err
		}
		if err := r.renderMustGetter(b, ctx, svc); err != nil {
			return err
		}
	}

	return nil
}

func (r *ContainerRenderer) renderBuild(b *bytes.Buffer, ctx *GenContext, svc *serviceDef) error {
	renderer := selectBuildRenderer(svc)
	return renderer.render(b, r, ctx, svc)
}

func (r *ContainerRenderer) renderPrivateGetter(b *bytes.Buffer, ctx *GenContext, svc *serviceDef) error {
	resType := svc.GetterType()
	renderer := selectPrivateGetterRenderer(svc, resType)
	return renderer.render(b, r, ctx, svc)
}

func (r *ContainerRenderer) renderGetter(b *bytes.Buffer, ctx *GenContext, svc *serviceDef) error {
	getter := r.getterRegistry.PublicService(svc.id)
	typeStr := r.importManager.typeString(svc.GetterType())

	fmt.Fprintf(b, "%s {\n", r.methodSignature(getter, typeStr))
	fmt.Fprintf(b, "\t%s.mu.Lock()\n", r.receiver)
	fmt.Fprintf(b, "\tdefer %s.mu.Unlock()\n", r.receiver)
	fmt.Fprintf(b, "\treturn %s\n", r.call(svc.privateGetterName))
	b.WriteString("}\n\n")
	return nil
}

func (r *ContainerRenderer) renderMustGetter(b *bytes.Buffer, ctx *GenContext, svc *serviceDef) error {
	getter := r.getterRegistry.PublicService(svc.id)
	mustGetter := r.getterRegistry.MustService(svc.id)
	typeStr := r.importManager.typeString(svc.GetterType())

	fmt.Fprintf(b, "func (%s *%s) %s() %s {\n", r.receiver, r.containerName, mustGetter, typeStr)
	fmt.Fprintf(b, "\tres, %s := %s\n", r.errName, r.call(getter))
	fmt.Fprintf(b, "\tif %s != nil {\n", r.errName)
	fmt.Fprintf(b, "\t\t%s.onMustCallFailed(%q, %s)\n", r.receiver, svc.id, r.errName)
	fmt.Fprintf(b, "\t\tpanic(%s)\n", r.errName)
	fmt.Fprintf(b, "\t}\n")
	fmt.Fprintf(b, "\treturn res\n")
	b.WriteString("}\n\n")
	return nil
}

func (r *ContainerRenderer) constructorCall(ctx *GenContext, svc *serviceDef, returnsErr bool) ([]string, string, error) {
	var stmts []string
	var args []string
	cons := svc.constructor
	for i, arg := range cons.argDefs {
		// IR resolved each argument against its effective parameter type
		// (element type for variadic positions, slice type for spreads).
		paramType := arg.Type
		if paramType == nil {
			paramType = types.Typ[types.Invalid]
		}
		argExpr, argStmts, err := r.buildArg(ctx, svc, arg, returnsErr, i, paramType)
		if err != nil {
			return nil, "", err
		}
		stmts = append(stmts, argStmts...)
		args = append(args, argExpr)
	}

	if cons.kind == "func" {
		ok, call := r.inliner.TryInline(cons, args)
		if ok {
			return stmts, call, nil
		}

		funcName := r.importManager.funcNameWithTypeArgs(cons.funcObj, cons.typeArgs)

		return stmts, fmt.Sprintf("%s(%s)", funcName, strings.Join(args, ", ")), nil
	}

	recv := cons.methodRecvID
	recvGetter := ctx.services[recv].privateGetterName
	recvExpr := r.call(recvGetter)
	recvVar := r.variable("recv", svc.id)
	if returnsErr {
		stmts = append(stmts, fmt.Sprintf("%s, %s := %s", recvVar, r.errName, recvExpr))
		stmts = append(stmts, serviceReceiverError(r.importManager, svc.id, recv))
	} else {
		stmts = append(stmts, fmt.Sprintf("%s, _ := %s", recvVar, recvExpr))
	}
	recvExpr = recvVar

	return stmts, fmt.Sprintf("%s.%s(%s)", recvExpr, cons.funcObj.Name(), strings.Join(args, ", ")), nil
}

func (r *ContainerRenderer) buildArg(ctx *GenContext, svc *serviceDef, arg *ir.Argument, returnsErr bool, argIndex int, paramType types.Type) (string, []string, error) {
	builder := getArgumentBuilder(arg.Kind)
	buildCtx := &argBuildContext{
		rnd:        r,
		genCtx:     ctx,
		service:    svc,
		argument:   arg,
		returnsErr: returnsErr,
		argIndex:   argIndex,
		paramType:  paramType,
	}
	return builder.build(buildCtx)
}

func (r *ContainerRenderer) getterBuildExpr(svc *serviceDef) string {
	return r.call(r.identGenerator.Build(svc.id))
}

func (r *ContainerRenderer) Render(cfg *di.Config, ctx *GenContext, body *bytes.Buffer) error {
	// Reserve fixed identifiers before the first import gets a name.
	r.importManager.ReserveAliases(types.Universe.Names()...)
	r.importManager.ReserveAliases("init", "res", "idx", "item", "yield")
	r.importManager.ReserveAliases(r.containerName, r.containerName+"Option", "New"+r.containerName,
		defaultParametersName(r.containerName), withErrorHandlerName(r.containerName), withParameterCasterName(r.containerName))

	r.receiver = r.importManager.localName("c")
	r.errName = r.importManager.localName("err")
	r.zeroName = r.importManager.localName("zero")
	r.importManager.ReserveImport("sync", "sync")
	r.importManager.ReserveImport("fmt", "fmt")
	r.importManager.ReserveImport(parametersPkgPath, "parameters")

	if err := r.assignNames(ctx); err != nil {
		return fmt.Errorf("assign names: %w", err)
	}

	hasParams := len(cfg.Parameters) > 0
	if err := r.renderContainerStruct(body, ctx, hasParams); err != nil {
		return err
	}

	if err := r.renderBuildFunctions(body, ctx); err != nil {
		return err
	}

	if err := r.renderGetterFunctions(body, ctx); err != nil {
		return err
	}

	return nil
}
