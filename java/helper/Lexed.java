import java.util.ArrayList;
import java.util.List;

/**
 * A source split into comments and code: the mask is the text with comments
 * blanked and literal contents replaced, so positions and lines stay.
 */
final class Lexed {
    /** A comment's span: start and end offsets, end exclusive. */
    record Span(int start, int end) {
    }

    private final String text;
    private final StringBuilder mask;
    private final List<Span> comments = new ArrayList<>();
    private int at;

    Lexed(String text) {
        this.text = text;
        this.mask = new StringBuilder(text);
        while (at < text.length()) {
            step();
        }
    }

    String mask() {
        return mask.toString();
    }

    List<Span> comments() {
        return comments;
    }

    private void step() {
        if (text.startsWith("//", at)) {
            comment(lineEnd(at));
            return;
        }
        if (text.startsWith("/*", at)) {
            int close = text.indexOf("*/", at + 2);
            comment(close < 0 ? text.length() : close + 2);
            return;
        }
        var quote = quoteAt();
        if (quote.isEmpty()) {
            at++;
        } else {
            literal(quote);
        }
    }

    /** The literal quote opening here, or "". */
    private String quoteAt() {
        if (text.startsWith("\"\"\"", at)) {
            return "\"\"\"";
        }
        char c = text.charAt(at);
        return c == '"' || c == '\'' ? String.valueOf(c) : "";
    }

    private int lineEnd(int from) {
        int newline = text.indexOf('\n', from);
        return newline < 0 ? text.length() : newline;
    }

    private void comment(int end) {
        comments.add(new Span(at, end));
        fill(at, end, ' ');
        at = end;
    }

    /** Skips a literal opened by quote, keeping its quotes. */
    private void literal(String quote) {
        int i = at + quote.length();
        while (i < text.length() && !text.startsWith(quote, i) && !endsLiteral(quote, i)) {
            i += text.charAt(i) == '\\' ? 2 : 1;
        }
        int end = Math.min(i, text.length());
        fill(at + quote.length(), end, 'x');
        at = Math.min(end + quote.length(), text.length());
    }

    private boolean endsLiteral(String quote, int i) {
        return quote.length() == 1 && text.charAt(i) == '\n';
    }

    private void fill(int start, int end, char with) {
        for (int i = start; i < end; i++) {
            if (mask.charAt(i) != '\n') {
                mask.setCharAt(i, with);
            }
        }
    }
}
