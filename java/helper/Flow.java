import com.sun.source.tree.AssertTree;
import com.sun.source.tree.BlockTree;
import com.sun.source.tree.BreakTree;
import com.sun.source.tree.CatchTree;
import com.sun.source.tree.ContinueTree;
import com.sun.source.tree.ExpressionStatementTree;
import com.sun.source.tree.IfTree;
import com.sun.source.tree.LiteralTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.ReturnTree;
import com.sun.source.tree.StatementTree;
import com.sun.source.tree.ThrowTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.YieldTree;
import com.sun.source.util.TreeScanner;

/** else after a branch that left, catch blocks that drop, hand-rolled asserts. */
final class Flow extends TreeScanner<Void, Void> {
    private final Hits hits;

    Flow(Hits hits) {
        this.hits = hits;
    }

    @Override
    public Void visitIf(IfTree node, Void unused) {
        if (node.getElseStatement() instanceof BlockTree otherwise) {
            earlyReturn(node, otherwise);
        }
        if (node.getElseStatement() == null && fails(only(node.getThenStatement()))) {
            hits.add(node, new Hits.Match("testassert", "fail", ""));
        }
        return super.visitIf(node, unused);
    }

    private void earlyReturn(IfTree node, BlockTree otherwise) {
        var then = leaves(node.getThenStatement());
        var other = then.isEmpty() ? leaves(otherwise) : "";
        if (!then.isEmpty()) {
            hits.add(node, new Hits.Match("earlyreturn", "body", then));
        } else if (!other.isEmpty()) {
            hits.add(node, new Hits.Match("earlyreturn", "else", other));
        }
    }

    /** How a branch leaves the surrounding flow, or "" when it falls through. */
    private static String leaves(StatementTree branch) {
        var last = branch;
        if (branch instanceof BlockTree block) {
            var statements = block.getStatements();
            last = statements.isEmpty() ? null : statements.get(statements.size() - 1);
        }
        if (last instanceof ReturnTree) {
            return "return";
        }
        if (last instanceof ThrowTree) {
            return "throw";
        }
        if (last instanceof BreakTree) {
            return "break";
        }
        if (last instanceof ContinueTree) {
            return "continue";
        }
        if (last instanceof YieldTree) {
            return "yield";
        }
        return exits(last) ? "System.exit" : "";
    }

    private static boolean exits(StatementTree statement) {
        return statement instanceof ExpressionStatementTree expression
                && expression.getExpression() instanceof MethodInvocationTree call
                && String.valueOf(call.getMethodSelect()).equals("System.exit");
    }

    /** The single statement of a branch, or null. */
    private static StatementTree only(StatementTree branch) {
        if (branch instanceof BlockTree block) {
            return block.getStatements().size() == 1 ? block.getStatements().get(0) : null;
        }
        return branch;
    }

    /** Whether the statement fails a test by hand. */
    private static boolean fails(StatementTree statement) {
        if (statement instanceof ThrowTree thrown) {
            return thrown.getExpression() instanceof NewClassTree created
                    && String.valueOf(created.getIdentifier()).endsWith("AssertionError");
        }
        if (statement instanceof ExpressionStatementTree expression
                && expression.getExpression() instanceof MethodInvocationTree call) {
            var name = String.valueOf(call.getMethodSelect());
            return name.equals("fail") || name.endsWith(".fail") && name.contains("Assert");
        }
        return false;
    }

    @Override
    public Void visitMethodInvocation(MethodInvocationTree node, Void unused) {
        var precise = Assertions.preciser(node);
        if (!precise.isEmpty()) {
            hits.add(node, new Hits.Match("testassert", "simplify", precise));
        }
        return super.visitMethodInvocation(node, unused);
    }

    @Override
    public Void visitAssert(AssertTree node, Void unused) {
        hits.add(node, new Hits.Match("testassert", "assert", ""));
        return super.visitAssert(node, unused);
    }

    @Override
    public Void visitCatch(CatchTree node, Void unused) {
        var kind = drops(node.getBlock());
        if (!kind.isEmpty()) {
            hits.add(node, new Hits.Match("swallowed", kind, node.getParameter().getName().toString()));
        }
        return super.visitCatch(node, unused);
    }

    /** How a catch block drops its exception, or "". */
    private static String drops(BlockTree block) {
        if (block.getStatements().isEmpty()) {
            return "empty";
        }
        var statement = only(block);
        if (statement != null && statement.getKind() == Tree.Kind.CONTINUE) {
            return "continue";
        }
        boolean nothing = statement instanceof ReturnTree returned
                && returned.getExpression() instanceof LiteralTree literal && literal.getValue() == null;
        return nothing ? "null" : "";
    }
}
