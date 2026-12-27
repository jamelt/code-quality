import com.sun.source.tree.ClassTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.VariableTree;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;
import javax.lang.model.element.Modifier;

/** What the class rules need to know about one named type. */
final class ClassFacts {
    private final SourceFile source;
    final ClassTree type;
    final List<MethodTree> methods = new ArrayList<>();
    /** The instance fields, name to declared type. */
    final Map<String, Tree> fields = new LinkedHashMap<>();

    ClassFacts(SourceFile source, ClassTree type) {
        this.source = source;
        this.type = type;
        for (var member : type.getMembers()) {
            if (member instanceof MethodTree method && !method.getName().contentEquals("<init>")) {
                methods.add(method);
            } else if (member instanceof VariableTree field
                    && !field.getModifiers().getFlags().contains(Modifier.STATIC)
                    && type.getKind() != Tree.Kind.INTERFACE) {
                fields.put(field.getName().toString(), field.getType());
            }
        }
    }

    Map<String, Object> facts(String name) {
        var cohesion = new Cohesion(this);
        var out = new LinkedHashMap<String, Object>();
        int at = source.typeName(type.getSimpleName().toString(), type, type.getModifiers());
        out.put("name", name);
        out.put("line", source.line(at));
        out.put("end", source.line(source.end(type) - 1));
        out.put("methods", methods.size());
        out.put("stateful", cohesion.stateful());
        out.put("groups", cohesion.groups());
        out.put("forwards", new Forwards(this).all());
        out.put("setters", new Setters(source, this).all());
        return out;
    }

    /** The simple names of the classes and interfaces the type builds on. */
    List<String> supertypes() {
        var out = type.getImplementsClause().stream().map(Types::simple).collect(Collectors.toList());
        if (type.getExtendsClause() != null) {
            out.add(Types.simple(type.getExtendsClause()));
        }
        return out;
    }
}
