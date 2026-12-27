import com.sun.source.tree.IfTree;
import com.sun.source.tree.StatementTree;
import com.sun.source.tree.Tree;
import com.sun.source.util.TreeScanner;
import java.util.ArrayList;
import java.util.List;

/**
 * Nested ifs scored as nakabonne/nestif scores Go's: per outermost if, a
 * nested if adds its if-depth, else-if and else add one, and else nests.
 */
final class Nesting extends TreeScanner<Void, Void> {
    /** An outermost if and its score. */
    record Chain(int line, int end, int value) {
    }

    private final SourceFile source;
    private final List<Chain> chains = new ArrayList<>();
    private int depth;
    private int value;

    private Nesting(SourceFile source) {
        this.source = source;
    }

    static List<Chain> of(SourceFile source, Tree body) {
        var nesting = new Nesting(source);
        body.accept(nesting, null);
        return nesting.chains;
    }

    @Override
    public Void visitIf(IfTree node, Void unused) {
        if (depth > 0) {
            branch(node, depth);
            return null;
        }
        value = 0;
        branch(node, 0);
        chains.add(new Chain(source.line(source.start(node)), source.line(source.end(node) - 1), value));
        return null;
    }

    private void branch(IfTree node, int cost) {
        value += cost;
        nested(node.getThenStatement());
        var otherwise = node.getElseStatement();
        if (otherwise instanceof IfTree chained) {
            branch(chained, 1);
        } else if (otherwise != null) {
            value++;
            nested(otherwise);
        }
    }

    private void nested(StatementTree statement) {
        depth++;
        statement.accept(this, null);
        depth--;
    }
}
