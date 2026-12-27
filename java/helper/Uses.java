import com.sun.source.tree.IdentifierTree;
import com.sun.source.tree.MemberReferenceTree;
import com.sun.source.tree.MemberSelectTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.VariableTree;
import com.sun.source.util.TreeScanner;
import java.util.HashSet;
import java.util.Set;
import java.util.TreeSet;

/**
 * The fields and sibling methods one method touches, by name: a bare name
 * unless the method declares it too, this.name, and calls of its own class.
 */
final class Uses extends TreeScanner<Void, Void> {
    final Set<String> fields = new TreeSet<>();
    final Set<String> calls = new TreeSet<>();
    private final Set<String> ownFields;
    private final Set<String> ownMethods;
    private final Set<String> locals = new HashSet<>();

    private Uses(Set<String> ownFields, Set<String> ownMethods) {
        this.ownFields = ownFields;
        this.ownMethods = ownMethods;
    }

    static Uses of(ClassFacts type, MethodTree method) {
        var names = type.methods.stream().map(m -> m.getName().toString()).collect(java.util.stream.Collectors.toSet());
        var uses = new Uses(type.fields.keySet(), names);
        method.accept(new TreeScanner<Void, Void>() {
            @Override
            public Void visitVariable(VariableTree node, Void unused) {
                uses.locals.add(node.getName().toString());
                return super.visitVariable(node, unused);
            }
        }, null);
        if (method.getBody() != null) {
            method.getBody().accept(uses, null);
        }
        return uses;
    }

    private void own(String name) {
        if (ownFields.contains(name)) {
            fields.add(name);
        }
    }

    private void call(String name) {
        if (ownMethods.contains(name)) {
            calls.add(name);
        }
    }

    @Override
    public Void visitIdentifier(IdentifierTree node, Void unused) {
        var name = node.getName().toString();
        if (!locals.contains(name)) {
            own(name);
        }
        return null;
    }

    @Override
    public Void visitMemberSelect(MemberSelectTree node, Void unused) {
        if (node.getExpression().toString().equals("this")) {
            own(node.getIdentifier().toString());
            return null;
        }
        return super.visitMemberSelect(node, unused);
    }

    @Override
    public Void visitMethodInvocation(MethodInvocationTree node, Void unused) {
        var select = node.getMethodSelect();
        if (select instanceof IdentifierTree name) {
            call(name.getName().toString());
        } else if (select instanceof MemberSelectTree member && member.getExpression().toString().equals("this")) {
            call(member.getIdentifier().toString());
        } else {
            select.accept(this, null);
        }
        node.getArguments().forEach(argument -> argument.accept(this, null));
        return null;
    }

    @Override
    public Void visitMemberReference(MemberReferenceTree node, Void unused) {
        if (node.getQualifierExpression().toString().equals("this")) {
            call(node.getName().toString());
        }
        return super.visitMemberReference(node, unused);
    }
}
