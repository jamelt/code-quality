import com.sun.source.tree.AssignmentTree;
import com.sun.source.tree.BlockTree;
import com.sun.source.tree.CaseTree;
import com.sun.source.tree.ClassTree;
import com.sun.source.tree.DoWhileLoopTree;
import com.sun.source.tree.EnhancedForLoopTree;
import com.sun.source.tree.ExpressionStatementTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.ForLoopTree;
import com.sun.source.tree.IfTree;
import com.sun.source.tree.LabeledStatementTree;
import com.sun.source.tree.LambdaExpressionTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.StatementTree;
import com.sun.source.tree.SwitchTree;
import com.sun.source.tree.SynchronizedTree;
import com.sun.source.tree.TryTree;
import com.sun.source.tree.VariableTree;
import com.sun.source.tree.WhileLoopTree;
import java.util.List;

/**
 * Statements counted as golangci-lint's funlen counts Go's: each statement is
 * one plus those nested in it, blocks are transparent, only an if's then
 * branch nests, and closures count inside the function that declares them.
 */
final class Statements {
    private Statements() {
    }

    static int count(List<? extends StatementTree> statements) {
        int total = 0;
        for (var statement : statements) {
            total += 1 + nested(statement);
        }
        return total;
    }

    private static int nested(StatementTree statement) {
        if (statement instanceof BlockTree block) {
            return count(block.getStatements()) - 1;
        }
        if (statement instanceof SwitchTree choice) {
            return cases(choice.getCases());
        }
        if (statement instanceof TryTree attempt) {
            return attempt(attempt);
        }
        if (statement instanceof LabeledStatementTree label) {
            return nested(label.getStatement());
        }
        var body = bodyOf(statement);
        if (body != null) {
            return body(body);
        }
        if (statement instanceof ClassTree local) {
            return methods(local);
        }
        return value(valueOf(statement));
    }

    /** The one statement a loop, if or lock runs, or null. */
    private static StatementTree bodyOf(StatementTree statement) {
        if (statement instanceof ForLoopTree loop) {
            return loop.getStatement();
        }
        if (statement instanceof EnhancedForLoopTree loop) {
            return loop.getStatement();
        }
        if (statement instanceof WhileLoopTree loop) {
            return loop.getStatement();
        }
        if (statement instanceof DoWhileLoopTree loop) {
            return loop.getStatement();
        }
        if (statement instanceof IfTree choice) {
            return choice.getThenStatement();
        }
        return statement instanceof SynchronizedTree lock ? lock.getBlock() : null;
    }

    private static int body(StatementTree statement) {
        if (statement instanceof BlockTree block) {
            return count(block.getStatements());
        }
        return count(List.of(statement));
    }

    private static int cases(List<? extends CaseTree> cases) {
        int total = 0;
        for (var choice : cases) {
            total += 1;
            if (choice.getStatements() != null) {
                total += count(choice.getStatements());
            } else if (choice.getBody() instanceof StatementTree statement) {
                total += body(statement);
            } else {
                total += 1;
            }
        }
        return total;
    }

    private static int attempt(TryTree attempt) {
        int total = count(attempt.getBlock().getStatements());
        for (var handler : attempt.getCatches()) {
            total += 1 + count(handler.getBlock().getStatements());
        }
        return attempt.getFinallyBlock() == null ? total : total + count(attempt.getFinallyBlock().getStatements());
    }

    /** The value a declaration or assignment gives, or null. */
    private static ExpressionTree valueOf(StatementTree statement) {
        if (statement instanceof VariableTree variable) {
            return variable.getInitializer();
        }
        if (statement instanceof ExpressionStatementTree expression
                && expression.getExpression() instanceof AssignmentTree assignment) {
            return assignment.getExpression();
        }
        return null;
    }

    private static int value(ExpressionTree value) {
        if (value instanceof LambdaExpressionTree lambda && lambda.getBody() instanceof BlockTree block) {
            return count(block.getStatements());
        }
        if (value instanceof NewClassTree created && created.getClassBody() != null) {
            return methods(created.getClassBody());
        }
        return 0;
    }

    private static int methods(ClassTree type) {
        int total = 0;
        for (var member : type.getMembers()) {
            if (member instanceof MethodTree method && method.getBody() != null) {
                total += count(method.getBody().getStatements());
            }
        }
        return total;
    }
}
