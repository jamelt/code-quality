import com.sun.source.tree.BlockTree;
import com.sun.source.tree.LambdaExpressionTree;
import com.sun.source.tree.Tree;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import javax.lang.model.element.Modifier;

/** The measures of one function. */
final class FunctionFacts {
    private final SourceFile source;
    private final Members.Declaration declaration;
    private final int nameOffset;

    FunctionFacts(SourceFile source, Members.Declaration declaration) {
        this.source = source;
        this.declaration = declaration;
        var method = declaration.method();
        this.nameOffset = source.methodName(declaration.simpleName(), method, method.getModifiers());
    }

    String name() {
        return declaration.typeName() + "." + declaration.simpleName();
    }

    int nameOffset() {
        return nameOffset;
    }

    /** A record's compact constructor: no parameter list after its name. */
    boolean compact() {
        if (!declaration.inRecord() || !declaration.isConstructor()) {
            return false;
        }
        var rest = source.mask.substring(nameOffset + declaration.simpleName().length()).stripLeading();
        return rest.startsWith("{");
    }

    Map<String, Object> all() {
        var method = declaration.method();
        var out = span(source, method, new At(name(), nameOffset));
        out.putAll(body(source, method.getBody(), source.line(nameOffset)));
        boolean exempt = method.getModifiers().getAnnotations().stream()
                .anyMatch(a -> a.getAnnotationType().toString().endsWith("Override"));
        var params = compact() ? List.of() : method.getParameters();
        out.put("exempt", exempt);
        out.put("exported", exported());
        out.put("signature", declaration.simpleName() + "(" + String.join(",",
                method.getParameters().stream().map(p -> String.valueOf(p.getType())).toList()) + ")");
        out.put("params", params.size());
        out.put("flags", exempt || compact() ? List.of() : Flags.of(method));
        new Notes(source).docBefore(name(), source.start(method))
                .ifPresent(doc -> out.put("doc", Notes.firstSentence(doc.doc())));
        return out;
    }

    private boolean exported() {
        return declaration.type().getKind() == Tree.Kind.INTERFACE
                || declaration.method().getModifiers().getFlags().contains(Modifier.PUBLIC);
    }

    static Map<String, Object> initializer(SourceFile source, BlockTree block, String name) {
        int brace = source.mask.indexOf('{', source.start(block));
        var out = span(source, block, new At(name, source.start(block)));
        out.put("offset", brace);
        out.putAll(body(source, block, source.line(source.start(block))));
        return out;
    }

    /** A block lambda: its parameters are its interface's, not its own. */
    static Map<String, Object> lambda(SourceFile source, LambdaExpressionTree lambda, String name) {
        var out = span(source, lambda, new At(name, source.start(lambda)));
        out.putAll(body(source, (BlockTree) lambda.getBody(), source.line(source.start(lambda))));
        out.put("exempt", true);
        out.put("params", lambda.getParameters().size());
        return out;
    }

    /** A function's name and the offset it is declared at. */
    private record At(String name, int offset) {
    }

    private static Map<String, Object> span(SourceFile source, Tree tree, At at) {
        var out = new LinkedHashMap<String, Object>();
        out.put("qualname", at.name());
        out.put("line", source.line(at.offset()));
        out.put("offset", at.offset());
        out.put("start", source.line(source.start(tree)));
        out.put("end", source.line(source.end(tree) - 1));
        return out;
    }

    /** What the body measures; a method without one measures nothing. */
    private static Map<String, Object> body(SourceFile source, BlockTree body, int line) {
        var out = new LinkedHashMap<String, Object>();
        if (body == null) {
            out.put("cyclo", 1);
            return out;
        }
        int open = source.line(source.start(body));
        int close = source.line(source.end(body) - 1);
        out.put("statements", Statements.count(body.getStatements()));
        out.put("lines", Math.max(0, close - line - 1 - source.commentOnly(line, close)));
        out.put("comments", source.commented(open, close));
        out.put("cyclo", 1 + Complexity.of(body));
        out.put("nestif", Nesting.of(source, body));
        return out;
    }
}
