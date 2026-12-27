import com.sun.source.tree.Tree;
import java.util.regex.Pattern;

/** Names of types as the rules read them. */
final class Types {
    private static final Pattern FUNCTIONAL = Pattern.compile(
            "(Int|Long|Double|To|Bi|Obj)?\\w*(Function|Supplier|Consumer|Predicate|Operator)|Runnable|Callable");

    private Types() {
    }

    /** A type's simple name, without packages and type arguments. */
    static String simple(Tree type) {
        if (type == null) {
            return "";
        }
        var name = type.toString();
        int generic = name.indexOf('<');
        if (generic >= 0) {
            name = name.substring(0, generic);
        }
        return name.substring(name.lastIndexOf('.') + 1);
    }

    static boolean isFunctional(Tree type) {
        return FUNCTIONAL.matcher(simple(type)).matches();
    }
}
