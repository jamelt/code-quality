import com.sun.source.tree.BinaryTree;
import com.sun.source.tree.CaseTree;
import com.sun.source.tree.CatchTree;
import com.sun.source.tree.ConditionalExpressionTree;
import com.sun.source.tree.DoWhileLoopTree;
import com.sun.source.tree.EnhancedForLoopTree;
import com.sun.source.tree.ForLoopTree;
import com.sun.source.tree.IfTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.WhileLoopTree;
import com.sun.source.util.TreeScanner;

/** Decision points as gocyclo counts them. */
final class Complexity extends TreeScanner<Void, Void> {
    private int points;

    static int of(Tree tree) {
        var counter = new Complexity();
        tree.accept(counter, null);
        return counter.points;
    }

    /** Whether the node is an and or an or. */
    static boolean isLogical(Tree tree) {
        return tree.getKind() == Tree.Kind.CONDITIONAL_AND || tree.getKind() == Tree.Kind.CONDITIONAL_OR;
    }

    @Override
    public Void visitIf(IfTree node, Void unused) {
        points++;
        return super.visitIf(node, unused);
    }

    @Override
    public Void visitForLoop(ForLoopTree node, Void unused) {
        points++;
        return super.visitForLoop(node, unused);
    }

    @Override
    public Void visitEnhancedForLoop(EnhancedForLoopTree node, Void unused) {
        points++;
        return super.visitEnhancedForLoop(node, unused);
    }

    @Override
    public Void visitWhileLoop(WhileLoopTree node, Void unused) {
        points++;
        return super.visitWhileLoop(node, unused);
    }

    @Override
    public Void visitDoWhileLoop(DoWhileLoopTree node, Void unused) {
        points++;
        return super.visitDoWhileLoop(node, unused);
    }

    @Override
    @SuppressWarnings("deprecation") // getExpressions is empty for default on every JDK
    public Void visitCase(CaseTree node, Void unused) {
        if (!node.getExpressions().isEmpty()) {
            points++;
        }
        return super.visitCase(node, unused);
    }

    @Override
    public Void visitCatch(CatchTree node, Void unused) {
        points++;
        return super.visitCatch(node, unused);
    }

    @Override
    public Void visitConditionalExpression(ConditionalExpressionTree node, Void unused) {
        points++;
        return super.visitConditionalExpression(node, unused);
    }

    @Override
    public Void visitBinary(BinaryTree node, Void unused) {
        if (isLogical(node)) {
            points++;
        }
        return super.visitBinary(node, unused);
    }
}
