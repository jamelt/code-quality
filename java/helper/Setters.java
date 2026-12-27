import com.sun.source.tree.AssignmentTree;
import com.sun.source.tree.IdentifierTree;
import com.sun.source.tree.MemberSelectTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.util.TreeScanner;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;

/** setX methods that store a parameter in a field. */
final class Setters {
    private static final Pattern NAME = Pattern.compile("set\\p{Lu}.*");
    private final SourceFile source;
    private final ClassFacts type;

    Setters(SourceFile source, ClassFacts type) {
        this.source = source;
        this.type = type;
    }

    List<Map<String, Object>> all() {
        var out = new ArrayList<Map<String, Object>>();
        for (var method : type.methods) {
            if (NAME.matcher(method.getName()).matches() && method.getBody() != null) {
                stored(method, out);
            }
        }
        return out;
    }

    private void stored(MethodTree method, List<Map<String, Object>> out) {
        method.getBody().accept(new TreeScanner<Void, Void>() {
            @Override
            public Void visitAssignment(AssignmentTree node, Void unused) {
                for (var parameter : method.getParameters()) {
                    if (node.getExpression().toString().contentEquals(parameter.getName()) && isField(node, method)) {
                        var setter = new LinkedHashMap<String, Object>();
                        int line = source.line(source.start(method));
                        setter.put("method", method.getName().toString());
                        setter.put("line", line);
                        setter.put("end", source.line(source.end(method) - 1));
                        setter.put("param", parameter.getName().toString());
                        setter.put("type", Types.simple(parameter.getType()));
                        out.add(setter);
                    }
                }
                return super.visitAssignment(node, unused);
            }
        }, null);
    }

    private boolean isField(AssignmentTree node, MethodTree method) {
        var target = node.getVariable();
        if (target instanceof MemberSelectTree select) {
            return select.getExpression().toString().equals("this")
                    && type.fields.containsKey(select.getIdentifier().toString());
        }
        return target instanceof IdentifierTree name && type.fields.containsKey(name.getName().toString())
                && method.getParameters().stream().noneMatch(p -> p.getName().equals(name.getName()));
    }
}
