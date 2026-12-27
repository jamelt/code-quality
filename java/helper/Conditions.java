import com.sun.source.tree.BinaryTree;
import com.sun.source.tree.ConditionalExpressionTree;
import com.sun.source.tree.DoWhileLoopTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.ForLoopTree;
import com.sun.source.tree.IdentifierTree;
import com.sun.source.tree.IfTree;
import com.sun.source.tree.LambdaExpressionTree;
import com.sun.source.tree.MemberSelectTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.ParenthesizedTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.UnaryTree;
import com.sun.source.tree.WhileLoopTree;
import com.sun.source.util.TreeScanner;
import java.util.ArrayList;
import java.util.List;

/** Conditions' && and || counts, and negations. */
final class Conditions extends TreeScanner<Void, Void> {
    /** A condition with boolean operators. */
    record Condition(int line, int ops) {
    }

    /** A negated condition with an else ("else") or a negated name ("name"). */
    record Negation(int line, String kind, String name) {
    }

    final List<Condition> conditions = new ArrayList<>();
    final List<Negation> negations = new ArrayList<>();
    private final SourceFile source;

    Conditions(SourceFile source) {
        this.source = source;
    }

    private void condition(ExpressionTree tested) {
        if (tested == null) {
            return;
        }
        var operators = new Operators();
        tested.accept(operators, null);
        if (operators.count > 0) {
            conditions.add(new Condition(source.line(source.start(tested)), operators.count));
        }
    }

    @Override
    public Void visitIf(IfTree node, Void unused) {
        condition(node.getCondition());
        var otherwise = node.getElseStatement();
        if (otherwise != null && otherwise.getKind() != Tree.Kind.IF && isNot(node.getCondition())) {
            negations.add(new Negation(source.line(source.start(node)), "else", ""));
        }
        return super.visitIf(node, unused);
    }

    @Override
    public Void visitWhileLoop(WhileLoopTree node, Void unused) {
        condition(node.getCondition());
        return super.visitWhileLoop(node, unused);
    }

    @Override
    public Void visitDoWhileLoop(DoWhileLoopTree node, Void unused) {
        condition(node.getCondition());
        return super.visitDoWhileLoop(node, unused);
    }

    @Override
    public Void visitForLoop(ForLoopTree node, Void unused) {
        condition(node.getCondition());
        return super.visitForLoop(node, unused);
    }

    @Override
    public Void visitConditionalExpression(ConditionalExpressionTree node, Void unused) {
        condition(node.getCondition());
        return super.visitConditionalExpression(node, unused);
    }

    @Override
    public Void visitUnary(UnaryTree node, Void unused) {
        if (node.getKind() == Tree.Kind.LOGICAL_COMPLEMENT) {
            var name = nameOf(node.getExpression());
            if (!name.isEmpty()) {
                negations.add(new Negation(source.line(source.start(node)), "name", name));
            }
        }
        return super.visitUnary(node, unused);
    }

    private static boolean isNot(ExpressionTree expression) {
        var inner = expression;
        while (inner instanceof ParenthesizedTree group) {
            inner = group.getExpression();
        }
        return inner.getKind() == Tree.Kind.LOGICAL_COMPLEMENT;
    }

    private static String nameOf(ExpressionTree expression) {
        if (expression instanceof IdentifierTree name) {
            return name.getName().toString();
        }
        if (expression instanceof MemberSelectTree select) {
            return select.getIdentifier().toString();
        }
        return expression instanceof MethodInvocationTree call ? nameOf(call.getMethodSelect()) : "";
    }

    /** Counts && and ||, leaving out lambdas. */
    private static final class Operators extends TreeScanner<Void, Void> {
        private int count;

        @Override
        public Void visitLambdaExpression(LambdaExpressionTree node, Void unused) {
            return null;
        }

        @Override
        public Void visitBinary(BinaryTree node, Void unused) {
            if (Complexity.isLogical(node)) {
                count++;
            }
            return super.visitBinary(node, unused);
        }
    }
}
