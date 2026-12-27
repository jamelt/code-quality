import com.sun.source.tree.AssignmentTree;
import com.sun.source.tree.BlockTree;
import com.sun.source.tree.ClassTree;
import com.sun.source.tree.CompoundAssignmentTree;
import com.sun.source.tree.CompilationUnitTree;
import com.sun.source.tree.ExpressionStatementTree;
import com.sun.source.tree.LabeledStatementTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.ReturnTree;
import com.sun.source.tree.StatementTree;
import com.sun.source.tree.Tree;
import java.util.Set;
import java.util.function.Function;

/** Whether text parses as Java statements or members that do something. */
final class Snippets {
    private static final Set<Tree.Kind> IDLE = Set.of(Tree.Kind.EMPTY_STATEMENT, Tree.Kind.BREAK,
            Tree.Kind.CONTINUE);
    private static final Set<Tree.Kind> STEPS = Set.of(Tree.Kind.PREFIX_INCREMENT, Tree.Kind.PREFIX_DECREMENT,
            Tree.Kind.POSTFIX_INCREMENT, Tree.Kind.POSTFIX_DECREMENT);
    /** Parses a whole compilation unit, or gives null when it does not parse. */
    private final Function<String, CompilationUnitTree> parse;

    Snippets(Function<String, CompilationUnitTree> parse) {
        this.parse = parse;
    }

    boolean isCode(String text) {
        var statements = parse.apply("class Snippet {\nvoid snippet() {\n" + text + "\n}\n}\n");
        if (statements != null) {
            var method = (MethodTree) type(statements).getMembers().get(0);
            return method.getBody().getStatements().stream().anyMatch(Snippets::hasEffect);
        }
        if (text.chars().noneMatch(c -> "{=(".indexOf(c) >= 0)) {
            return false;
        }
        var members = parse.apply("class Snippet {\n" + text + "\n}\n");
        return members != null && !type(members).getMembers().isEmpty();
    }

    private static ClassTree type(CompilationUnitTree unit) {
        return (ClassTree) unit.getTypeDecls().get(0);
    }

    private static boolean hasEffect(StatementTree statement) {
        if (statement instanceof ExpressionStatementTree run) {
            var expression = run.getExpression();
            return expression instanceof MethodInvocationTree || expression instanceof AssignmentTree
                    || expression instanceof CompoundAssignmentTree || expression instanceof NewClassTree
                    || STEPS.contains(expression.getKind());
        }
        if (statement instanceof ReturnTree returned) {
            return returned.getExpression() != null;
        }
        if (statement instanceof BlockTree block) {
            return block.getStatements().stream().anyMatch(Snippets::hasEffect);
        }
        if (statement instanceof LabeledStatementTree label) {
            return !Character.isUpperCase(label.getLabel().charAt(0)) && hasEffect(label.getStatement());
        }
        return !IDLE.contains(statement.getKind());
    }
}
