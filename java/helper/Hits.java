import com.sun.source.tree.Tree;
import java.util.ArrayList;
import java.util.List;

/** The places the syntactic rules matched in one file. */
final class Hits {
    /** A match: the rule, what kind, a name or number, and its lines. */
    record Hit(String rule, String kind, String detail, String func, int line, int end) {
    }

    final List<Hit> found = new ArrayList<>();
    private final SourceFile source;

    Hits(SourceFile source) {
        this.source = source;
    }

    void add(Tree tree, Match match) {
        found.add(new Hit(match.rule(), match.kind(), match.detail(), match.func(),
                source.line(source.start(tree)), source.line(source.end(tree) - 1)));
    }

    /** What matched, apart from where. */
    record Match(String rule, String kind, String detail, String func) {
        Match(String rule, String kind, String detail) {
            this(rule, kind, detail, "");
        }
    }
}
