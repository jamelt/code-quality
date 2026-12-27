import com.sun.source.tree.ClassTree;
import com.sun.source.tree.LambdaExpressionTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.Tree;
import com.sun.source.util.TreeScanner;
import java.util.Set;

/** Risky work a class does when it loads, without anyone asking. */
final class Init extends TreeScanner<Void, Void> {
    private static final Set<String> CALLS = Set.of("System.exit", "System.getenv", "System.getProperty",
            "System.setProperty", "System.loadLibrary", "Runtime.getRuntime", "DriverManager.getConnection");
    private static final Set<String> OWNERS = Set.of("Files.", "Executors.");
    private static final Set<String> OPENS = Set.of("FileInputStream", "FileOutputStream", "FileReader",
            "FileWriter", "RandomAccessFile", "Socket", "ServerSocket", "DatagramSocket");
    private final Hits hits;
    private final String func;

    Init(Hits hits, String func) {
        this.hits = hits;
        this.func = func;
    }

    private void add(Tree node, String operation) {
        hits.add(node, new Hits.Match("init", "call", operation, func));
    }

    @Override
    public Void visitMethodInvocation(MethodInvocationTree node, Void unused) {
        var call = String.valueOf(node.getMethodSelect());
        if (CALLS.contains(call) || OWNERS.stream().anyMatch(call::startsWith)) {
            add(node, call);
        } else if (call.endsWith(".start") && node.getArguments().isEmpty()) {
            add(node, "Thread.start");
        }
        return super.visitMethodInvocation(node, unused);
    }

    @Override
    public Void visitNewClass(NewClassTree node, Void unused) {
        var type = String.valueOf(node.getIdentifier());
        if (OPENS.contains(type)) {
            add(node, "new " + type);
        }
        node.getArguments().forEach(argument -> argument.accept(this, null));
        return null;
    }

    /** A lambda or class body runs later, if at all. */
    @Override
    public Void visitLambdaExpression(LambdaExpressionTree node, Void unused) {
        return null;
    }

    @Override
    public Void visitClass(ClassTree node, Void unused) {
        return null;
    }
}
