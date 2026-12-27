import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;

/**
 * The copy PMD reads: the bodies it would not score, presented as methods.
 * Each edit keeps the lines it replaces, so only columns move.
 */
final class Presentation {
    private record Edit(int start, int end, String text) {
    }

    private final String source;
    private final List<Edit> edits = new ArrayList<>();
    private String presented;

    Presentation(String source) {
        this.source = source;
    }

    /** Replaces source between two offsets, keeping its line breaks. */
    void replace(int start, int end, String text) {
        long breaks = source.substring(start, end).chars().filter(c -> c == '\n').count();
        edits.add(new Edit(start, end, text + "\n".repeat((int) breaks)));
    }

    void insert(int at, String text) {
        replace(at, at, text);
    }

    String text() {
        if (presented == null) {
            var out = new StringBuilder(source);
            edits.sort(Comparator.comparingInt(Edit::start).reversed());
            for (var edit : edits) {
                out.replace(edit.start(), edit.end(), edit.text());
            }
            presented = out.toString();
        }
        return presented;
    }

    /** The column in the copy of what the source has at offset. */
    int column(int offset) {
        int moved = offset;
        for (var edit : edits) {
            if (edit.end() <= offset) {
                moved += edit.text().length() - (edit.end() - edit.start());
            }
        }
        return moved - text().lastIndexOf('\n', moved - 1);
    }
}
