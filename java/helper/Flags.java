import com.sun.source.tree.BinaryTree;
import com.sun.source.tree.ConditionalExpressionTree;
import com.sun.source.tree.DoWhileLoopTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.ForLoopTree;
import com.sun.source.tree.IdentifierTree;
import com.sun.source.tree.IfTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.ParenthesizedTree;
import com.sun.source.tree.SwitchTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.UnaryTree;
import com.sun.source.tree.WhileLoopTree;
import com.sun.source.util.TreeScanner;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/** The boolean parameters a method branches on. */
final class Flags extends TreeScanner<Void, Void> {
    private static final Set<String> BOOLEANS = Set.of("boolean", "Boolean", "java.lang.Boolean");
    private final Set<String> tested = new HashSet<>();

    static List<String> of(MethodTree method) {
        var booleans = method.getParameters().stream()
                .filter(p -> BOOLEANS.contains(String.valueOf(p.getType())))
                .map(p -> p.getName().toString())
                .toList();
        if (booleans.isEmpty() || method.getBody() == null) {
            return List.of();
        }
        var flags = new Flags();
        method.getBody().accept(flags, null);
        return booleans.stream().filter(flags.tested::contains).toList();
    }

    /** The names a condition tests directly, through parentheses, !, && and ||. */
    private void test(ExpressionTree condition) {
        if (condition instanceof IdentifierTree name) {
            tested.add(name.getName().toString());
        } else if (condition instanceof ParenthesizedTree group) {
            test(group.getExpression());
        } else if (condition instanceof UnaryTree not && not.getKind() == Tree.Kind.LOGICAL_COMPLEMENT) {
            test(not.getExpression());
        } else if (condition instanceof BinaryTree both && Complexity.isLogical(both)) {
            test(both.getLeftOperand());
            test(both.getRightOperand());
        }
    }

    @Override
    public Void visitIf(IfTree node, Void unused) {
        test(node.getCondition());
        return super.visitIf(node, unused);
    }

    @Override
    public Void visitWhileLoop(WhileLoopTree node, Void unused) {
        test(node.getCondition());
        return super.visitWhileLoop(node, unused);
    }

    @Override
    public Void visitDoWhileLoop(DoWhileLoopTree node, Void unused) {
        test(node.getCondition());
        return super.visitDoWhileLoop(node, unused);
    }

    @Override
    public Void visitForLoop(ForLoopTree node, Void unused) {
        test(node.getCondition());
        return super.visitForLoop(node, unused);
    }

    @Override
    public Void visitConditionalExpression(ConditionalExpressionTree node, Void unused) {
        test(node.getCondition());
        return super.visitConditionalExpression(node, unused);
    }

    @Override
    public Void visitSwitch(SwitchTree node, Void unused) {
        test(node.getExpression());
        return super.visitSwitch(node, unused);
    }
}
