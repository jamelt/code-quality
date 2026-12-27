import com.sun.source.tree.ImportTree;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.Map;

/** Everything the helper reports about one parsed file. */
final class FileFacts {
    private final SourceFile source;
    private final Snippets snippets;

    FileFacts(SourceFile source, Snippets snippets) {
        this.source = source;
        this.snippets = snippets;
    }

    void addTo(Map<String, Object> out) {
        var hits = new Hits(source);
        var members = new Members(source, hits);
        members.walk();
        source.unit.accept(new Flow(hits), null);
        var literals = new Literals(source, hits);
        source.unit.accept(literals, null);
        var conditions = new Conditions(source);
        source.unit.accept(conditions, null);
        for (var run : new Commented(source, snippets::isCode).runs()) {
            hits.found.add(new Hits.Hit("commentedcode", "block", "", "", run.line(), run.end()));
        }
        for (var function : members.functions) {
            function.put("column", members.presentation.column((int) function.remove("offset")));
        }
        out.put("presented", members.presentation.text());
        var notes = new Notes(source);
        out.put("generated", notes.generated());
        out.put("code_lines", source.codeLineCount());
        out.put("imports", source.unit.getImports().stream().map(this::imported).toList());
        out.put("functions", members.functions);
        out.put("classes", members.classes);
        out.put("docs", members.docs);
        out.put("scopes", members.scopes);
        out.put("comments", notes.lines());
        out.put("conditions", conditions.conditions);
        out.put("negations", conditions.negations);
        out.put("strings", new ArrayList<>(literals.strings));
        out.put("choices", literals.choices);
        out.put("hits", hits.found);
        out.put("rewrites", members.rewrites);
    }

    private Map<String, Object> imported(ImportTree statement) {
        var out = new LinkedHashMap<String, Object>();
        out.put("module", statement.getQualifiedIdentifier().toString());
        out.put("line", source.line(source.start(statement)));
        return out;
    }
}
