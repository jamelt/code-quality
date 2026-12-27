import com.sun.source.tree.BinaryTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.LiteralTree;
import com.sun.source.tree.MemberSelectTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.ParenthesizedTree;
import com.sun.source.tree.Tree;

/**
 * Test assertions that have a more precise form, by syntax: without the
 * test library on a classpath no tool can resolve them by type.
 */
final class Assertions {
    private Assertions() {
    }

    /** The assertion that says it better, or "". */
    static String preciser(MethodInvocationTree call) {
        var select = call.getMethodSelect();
        var name = select instanceof MemberSelectTree member ? member.getIdentifier().toString() : select.toString();
        for (var argument : call.getArguments()) {
            var found = forArgument(name, argument);
            if (!found.isEmpty()) {
                return found;
            }
        }
        return "";
    }

    private static String forArgument(String assertion, ExpressionTree argument) {
        if (assertion.equals("assertEquals") && argument instanceof LiteralTree literal
                && literal.getValue() instanceof Boolean value) {
            return value ? "assertTrue" : "assertFalse";
        }
        boolean wanted = assertion.equals("assertTrue");
        if (!wanted && !assertion.equals("assertFalse")) {
            return "";
        }
        var condition = argument;
        while (condition instanceof ParenthesizedTree group) {
            condition = group.getExpression();
        }
        if (condition.getKind() == Tree.Kind.LOGICAL_COMPLEMENT) {
            return wanted ? "assertFalse" : "assertTrue";
        }
        if (isEquals(condition)) {
            return wanted ? "assertEquals" : "assertNotEquals";
        }
        return comparison(condition, wanted);
    }

    private static boolean isEquals(ExpressionTree condition) {
        return condition instanceof MethodInvocationTree call && call.getArguments().size() == 1
                && call.getMethodSelect() instanceof MemberSelectTree member
                && member.getIdentifier().contentEquals("equals");
    }

    /** What an == or != condition asserts, or "". */
    private static String comparison(ExpressionTree condition, boolean wanted) {
        var kind = condition.getKind();
        if (kind != Tree.Kind.EQUAL_TO && kind != Tree.Kind.NOT_EQUAL_TO) {
            return "";
        }
        var sides = (BinaryTree) condition;
        boolean same = wanted == (kind == Tree.Kind.EQUAL_TO);
        var not = same ? "" : "Not";
        if (isNull(sides.getLeftOperand()) || isNull(sides.getRightOperand())) {
            return "assert" + not + "Null";
        }
        // without types: equality for values, identity for references
        return "assert" + not + "Equals (assert" + not + "Same for references)";
    }

    private static boolean isNull(ExpressionTree side) {
        return side.getKind() == Tree.Kind.NULL_LITERAL;
    }
}
