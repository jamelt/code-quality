import com.sun.source.tree.ExpressionStatementTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.IdentifierTree;
import com.sun.source.tree.MemberSelectTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.ReturnTree;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Methods that only hand their parameters, unchanged, to the same method on
 * one field. A field of one of the type's own supertypes is a decorated
 * object, not a layer to remove.
 */
final class Forwards {
    private final ClassFacts type;

    Forwards(ClassFacts type) {
        this.type = type;
    }

    Map<String, String> all() {
        var decorated = type.supertypes();
        var out = new LinkedHashMap<String, String>();
        for (var method : type.methods) {
            var field = target(method);
            if (!field.isEmpty() && !decorated.contains(Types.simple(type.fields.get(field)))) {
                out.put(method.getName().toString(), field);
            }
        }
        return out;
    }

    /** The field the method forwards to, or "". */
    private String target(MethodTree method) {
        var call = onlyCall(method);
        if (call == null || !(call.getMethodSelect() instanceof MemberSelectTree select)
                || !select.getIdentifier().equals(method.getName()) || !passesOn(method, call)) {
            return "";
        }
        var name = fieldName(select.getExpression());
        boolean parameter = method.getParameters().stream().anyMatch(p -> p.getName().contentEquals(name));
        return type.fields.containsKey(name) && !parameter ? name : "";
    }

    private static MethodInvocationTree onlyCall(MethodTree method) {
        if (method.getBody() == null || method.getBody().getStatements().size() != 1) {
            return null;
        }
        var statement = method.getBody().getStatements().get(0);
        ExpressionTree expression = null;
        if (statement instanceof ReturnTree returned) {
            expression = returned.getExpression();
        } else if (statement instanceof ExpressionStatementTree run) {
            expression = run.getExpression();
        }
        return expression instanceof MethodInvocationTree call ? call : null;
    }

    private static boolean passesOn(MethodTree method, MethodInvocationTree call) {
        var names = method.getParameters().stream().map(p -> p.getName().toString()).toList();
        var passed = call.getArguments().stream().map(Object::toString).toList();
        return names.equals(passed);
    }

    private static String fieldName(ExpressionTree expression) {
        if (expression instanceof IdentifierTree name) {
            return name.getName().toString();
        }
        if (expression instanceof MemberSelectTree select && select.getExpression().toString().equals("this")) {
            return select.getIdentifier().toString();
        }
        return "";
    }
}
