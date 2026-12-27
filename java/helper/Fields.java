import com.sun.source.tree.AnnotationTree;
import com.sun.source.tree.ClassTree;
import com.sun.source.tree.VariableTree;
import java.util.Set;
import javax.lang.model.element.Modifier;

/** A type's fields: function fields, injected ones and risky static values. */
final class Fields {
    private static final Set<String> INJECTIONS = Set.of("Autowired", "Inject", "Resource");
    private final Hits hits;

    Fields(Hits hits) {
        this.hits = hits;
    }

    void check(ClassTree type, String name) {
        for (var member : type.getMembers()) {
            if (member instanceof VariableTree field) {
                check(field, name);
            }
        }
    }

    private void check(VariableTree field, String type) {
        var name = field.getName().toString();
        boolean constant = field.getModifiers().getFlags().contains(Modifier.STATIC);
        if (constant && field.getInitializer() != null) {
            field.getInitializer().accept(new Init(hits, type), null);
        }
        if (!constant && Types.isFunctional(field.getType())) {
            hits.add(field, new Hits.Match("funcfields", "field", type + "." + name, type));
        }
        for (AnnotationTree annotation : field.getModifiers().getAnnotations()) {
            var injection = Types.simple(annotation.getAnnotationType());
            if (INJECTIONS.contains(injection)) {
                hits.add(field, new Hits.Match("setter", "field", name + "@" + injection, type));
            }
        }
    }
}
