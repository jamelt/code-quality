import com.sun.source.tree.BlockTree;
import com.sun.source.tree.ClassTree;
import com.sun.source.tree.LambdaExpressionTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.VariableTree;
import com.sun.source.util.TreeScanner;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/**
 * Walks types to their functions: methods, constructors, initializers and
 * the methods of anonymous classes held by fields. Anonymous and local
 * classes inside a function belong to that function.
 */
final class Members {
    /** An initializer or compact constructor, to be shown to PMD as a method. */
    record Rewrite(String kind, String func, int line, int column) {
    }

    final List<Map<String, Object>> functions = new ArrayList<>();
    final List<Map<String, Object>> classes = new ArrayList<>();
    final List<List<Map<String, Object>>> scopes = new ArrayList<>();
    final List<Notes.Doc> docs = new ArrayList<>();
    final List<Rewrite> rewrites = new ArrayList<>();
    final Presentation presentation;
    private final SourceFile source;
    private final Hits hits;
    private final Notes notes;

    Members(SourceFile source, Hits hits) {
        this.source = source;
        this.hits = hits;
        this.notes = new Notes(source);
        this.presentation = new Presentation(source.text);
    }

    void walk() {
        for (var declaration : source.unit.getTypeDecls()) {
            if (declaration instanceof ClassTree type) {
                type(type, type.getSimpleName().toString());
            }
        }
    }

    private void type(ClassTree type, String name) {
        describe(type, name);
        for (var member : type.getMembers()) {
            if (member instanceof MethodTree method) {
                method(new Declaration(method, type, name));
            } else if (member instanceof BlockTree block) {
                initializer(block, name);
            } else if (member instanceof ClassTree nested) {
                type(nested, name + "." + nested.getSimpleName());
            } else if (member instanceof VariableTree field) {
                held(field, name + "." + field.getName());
            }
        }
    }

    /** A named type's facts, fields, units and Javadoc. */
    private void describe(ClassTree type, String name) {
        new Fields(hits).check(type, name);
        if (type.getSimpleName().length() > 0) {
            var facts = new ClassFacts(source, type);
            classes.add(facts.facts(name));
            scopes.add(Units.of(source, facts, name));
            notes.docBefore(name, source.start(type)).ifPresent(docs::add);
        }
    }

    private void method(Declaration declaration) {
        notes.docBefore(declaration.typeName() + "." + declaration.simpleName(), source.start(declaration.method()))
                .ifPresent(docs::add);
        var facts = new FunctionFacts(source, declaration);
        functions.add(facts.all());
        if (facts.compact()) {
            int at = facts.nameOffset();
            presentation.replace(at, at + declaration.simpleName().length(), standIn());
            rewrites.add(new Rewrite("compact", facts.name(), source.line(at), source.column(at)));
        }
    }

    private void initializer(BlockTree block, String type) {
        var kind = block.isStatic() ? "static" : "instance";
        var name = type + (block.isStatic() ? ".static" : ".init");
        int brace = source.mask.indexOf('{', source.start(block));
        functions.add(FunctionFacts.initializer(source, block, name));
        if (block.isStatic()) {
            block.accept(new Init(hits, name), null);
        }
        presentation.insert(brace, standIn() + " ");
        rewrites.add(new Rewrite(kind, name, source.line(brace), source.column(brace)));
    }

    /** The header of the next rewrite's stand-in method, numbered like it. */
    private String standIn() {
        return "void __cq" + rewrites.size() + "()";
    }

    /**
     * The functions a field's value declares: the methods of its anonymous
     * classes, and its block lambdas, which are in no method.
     */
    private void held(VariableTree field, String name) {
        var initializer = field.getInitializer();
        if (initializer == null) {
            return;
        }
        initializer.accept(new TreeScanner<Void, Void>() {
            @Override
            public Void visitNewClass(NewClassTree created, Void unused) {
                if (created.getClassBody() == null) {
                    return super.visitNewClass(created, unused);
                }
                type(created.getClassBody(), name);
                return null;
            }

            @Override
            public Void visitLambdaExpression(LambdaExpressionTree lambda, Void unused) {
                if (lambda.getBody() instanceof BlockTree body) {
                    lambda(lambda, body, name);
                    return null;
                }
                return super.visitLambdaExpression(lambda, unused);
            }
        }, null);
    }

    private void lambda(LambdaExpressionTree lambda, BlockTree body, String name) {
        functions.add(FunctionFacts.lambda(source, lambda, name));
        int start = source.start(lambda);
        presentation.replace(start, source.start(body), "new Object() { " + standIn() + " ");
        presentation.insert(source.end(body), " }");
        rewrites.add(new Rewrite("lambda", name, source.line(start), source.column(start)));
    }

    /** A method, its type and the type's qualified name. */
    record Declaration(MethodTree method, ClassTree type, String typeName) {
        boolean isConstructor() {
            return method.getName().contentEquals("<init>");
        }

        String simpleName() {
            return (isConstructor() ? type.getSimpleName() : method.getName()).toString();
        }

        boolean inRecord() {
            return type.getKind() == Tree.Kind.RECORD;
        }
    }
}
