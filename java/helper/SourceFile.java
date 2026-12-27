import com.sun.source.tree.CompilationUnitTree;
import com.sun.source.tree.Tree;
import com.sun.source.util.Trees;
import java.util.Arrays;
import java.util.BitSet;
import java.util.regex.Pattern;

/** One parsed file: positions, lines, and which lines hold code or comments. */
final class SourceFile {
    final String text;
    final CompilationUnitTree unit;
    final Lexed lexed;
    final String mask;
    private final Trees trees;
    private final int[] lineStarts;
    private final BitSet codeLines = new BitSet();
    private final BitSet commentLines = new BitSet();

    SourceFile(String text, CompilationUnitTree unit, Trees trees) {
        this.text = text;
        this.unit = unit;
        this.trees = trees;
        this.lexed = new Lexed(text);
        this.mask = lexed.mask();
        this.lineStarts = lineStarts(text);
        for (int i = 0; i < mask.length(); i++) {
            if (!Character.isWhitespace(mask.charAt(i))) {
                codeLines.set(line(i));
            }
        }
        for (var comment : lexed.comments()) {
            commentLines.set(line(comment.start()), line(comment.end() - 1) + 1);
        }
    }

    private static int[] lineStarts(String text) {
        var starts = new int[(int) text.chars().filter(c -> c == '\n').count() + 1];
        int n = 1;
        for (int i = 0; i < text.length(); i++) {
            if (text.charAt(i) == '\n') {
                starts[n++] = i + 1;
            }
        }
        return starts;
    }

    int start(Tree tree) {
        return (int) trees.getSourcePositions().getStartPosition(unit, tree);
    }

    int end(Tree tree) {
        return (int) trees.getSourcePositions().getEndPosition(unit, tree);
    }

    /** The 1-based line of an offset. */
    int line(int offset) {
        int found = Arrays.binarySearch(lineStarts, offset);
        return found >= 0 ? found + 1 : -found - 1;
    }

    /** The 1-based column of an offset, a tab counting one. */
    int column(int offset) {
        return offset - lineStarts[line(offset) - 1] + 1;
    }

    /** Where a method or constructor's name is declared: before "(" or "{". */
    int methodName(String name, Tree method, Tree modifiers) {
        return declared(Pattern.quote(name) + "\\s*[({]", method, modifiers);
    }

    /** Where a type's name is declared. */
    int typeName(String name, Tree type, Tree modifiers) {
        return declared(Pattern.quote(name) + "(?![\\w$])", type, modifiers);
    }

    /** The first match after the declaration's modifiers, else from its start. */
    private int declared(String name, Tree declaration, Tree modifiers) {
        int after = end(modifiers);
        int from = after < 0 ? start(declaration) : after;
        var found = Pattern.compile("(?<![\\w$])" + name).matcher(mask);
        return found.find(from) ? found.start() : from;
    }

    boolean holdsOnlyComment(int line) {
        return commentLines.get(line) && !codeLines.get(line);
    }

    int codeLineCount() {
        return codeLines.cardinality();
    }

    /** Lines strictly between first and last that hold a comment. */
    int commented(int first, int last) {
        return between(commentLines, first, last);
    }

    /** Lines strictly between first and last that hold only a comment. */
    int commentOnly(int first, int last) {
        var only = (BitSet) commentLines.clone();
        only.andNot(codeLines);
        return between(only, first, last);
    }

    private static int between(BitSet lines, int first, int last) {
        return last - first < 2 ? 0 : lines.get(first + 1, last).cardinality();
    }
}
