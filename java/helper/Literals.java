import com.sun.source.tree.AnnotationTree;
import com.sun.source.tree.BinaryTree;
import com.sun.source.tree.CaseTree;
import com.sun.source.tree.CompoundAssignmentTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.LiteralTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.ParenthesizedTree;
import com.sun.source.tree.ReturnTree;
import com.sun.source.tree.SwitchExpressionTree;
import com.sun.source.tree.SwitchTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.UnaryTree;
import com.sun.source.tree.VariableTree;
import com.sun.source.util.TreeScanner;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import javax.lang.model.element.Modifier;

/**
 * String literals, switches over strings, and numbers where go-mnd looks for
 * them. Annotation values and constants' declarations are named already.
 */
final class Literals extends TreeScanner<Void, Void> {
    /** A decoded string and its line. */
    record Text(String text, int line) {
    }

    private static final Set<Tree.Kind> COMPARISONS = Set.of(Tree.Kind.EQUAL_TO, Tree.Kind.NOT_EQUAL_TO,
            Tree.Kind.LESS_THAN, Tree.Kind.GREATER_THAN, Tree.Kind.LESS_THAN_EQUAL, Tree.Kind.GREATER_THAN_EQUAL);
    private static final Set<Tree.Kind> NUMBERS = Set.of(Tree.Kind.INT_LITERAL, Tree.Kind.LONG_LITERAL,
            Tree.Kind.FLOAT_LITERAL, Tree.Kind.DOUBLE_LITERAL);

    final List<Text> strings = new ArrayList<>();
    final List<List<Text>> choices = new ArrayList<>();
    private final SourceFile source;
    private final Hits hits;

    Literals(SourceFile source, Hits hits) {
        this.source = source;
        this.hits = hits;
    }

    @Override
    public Void visitAnnotation(AnnotationTree node, Void unused) {
        return null;
    }

    @Override
    public Void visitVariable(VariableTree node, Void unused) {
        var flags = node.getModifiers().getFlags();
        if (flags.contains(Modifier.STATIC) && flags.contains(Modifier.FINAL)) {
            return null;
        }
        return super.visitVariable(node, unused);
    }

    @Override
    public Void visitLiteral(LiteralTree node, Void unused) {
        if (node.getValue() instanceof String text) {
            strings.add(new Text(text, source.line(source.start(node))));
        }
        return null;
    }

    @Override
    public Void visitSwitch(SwitchTree node, Void unused) {
        choose(node.getCases());
        return super.visitSwitch(node, unused);
    }

    @Override
    public Void visitSwitchExpression(SwitchExpressionTree node, Void unused) {
        choose(node.getCases());
        return super.visitSwitchExpression(node, unused);
    }

    @SuppressWarnings("deprecation") // getExpressions reads labels on every JDK
    private void choose(List<? extends CaseTree> cases) {
        var labels = new ArrayList<Text>();
        for (var choice : cases) {
            for (var label : choice.getExpressions()) {
                if (label instanceof LiteralTree literal && literal.getValue() instanceof String text) {
                    labels.add(new Text(text, source.line(source.start(label))));
                }
            }
        }
        if (!labels.isEmpty()) {
            choices.add(labels);
        }
    }

    @Override
    @SuppressWarnings("deprecation") // getExpressions reads labels on every JDK
    public Void visitCase(CaseTree node, Void unused) {
        node.getExpressions().forEach(label -> number(label, "case"));
        return super.visitCase(node, unused);
    }

    @Override
    public Void visitMethodInvocation(MethodInvocationTree node, Void unused) {
        node.getArguments().forEach(argument -> number(argument, "argument"));
        return super.visitMethodInvocation(node, unused);
    }

    @Override
    public Void visitNewClass(NewClassTree node, Void unused) {
        node.getArguments().forEach(argument -> number(argument, "argument"));
        return super.visitNewClass(node, unused);
    }

    @Override
    public Void visitBinary(BinaryTree node, Void unused) {
        var context = COMPARISONS.contains(node.getKind()) ? "condition" : "operation";
        number(node.getLeftOperand(), context);
        number(node.getRightOperand(), context);
        return super.visitBinary(node, unused);
    }

    @Override
    public Void visitCompoundAssignment(CompoundAssignmentTree node, Void unused) {
        number(node.getExpression(), "operation");
        return super.visitCompoundAssignment(node, unused);
    }

    @Override
    public Void visitReturn(ReturnTree node, Void unused) {
        number(node.getExpression(), "return");
        return super.visitReturn(node, unused);
    }

    /** Records expression when it is a number other than 0 and 1. */
    private void number(ExpressionTree expression, String context) {
        var value = expression;
        while (value instanceof ParenthesizedTree || value instanceof UnaryTree) {
            value = value instanceof UnaryTree unary ? unary.getExpression()
                    : ((ParenthesizedTree) value).getExpression();
        }
        if (value instanceof LiteralTree literal && NUMBERS.contains(literal.getKind()) && !trivial(literal)) {
            var written = source.text.substring(source.start(literal), source.end(literal));
            hits.add(literal, new Hits.Match("mnd", context, written));
        }
    }

    private static boolean trivial(LiteralTree literal) {
        double value = ((Number) literal.getValue()).doubleValue();
        return value == 0 || value == 1;
    }
}
