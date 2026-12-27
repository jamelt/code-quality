import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import javax.lang.model.element.Modifier;

/**
 * LCOM4: methods that share a field or call one another are one group.
 * Static and one-statement methods, and those touching nothing, are left out.
 */
final class Cohesion {
    /** Each method's touched names; overloads share one. */
    private final Map<String, Set<String>> uses = new TreeMap<>();
    private final Map<String, String> parent = new HashMap<>();

    Cohesion(ClassFacts type) {
        for (var method : type.methods) {
            boolean stateless = method.getModifiers().getFlags().contains(Modifier.STATIC)
                    || method.getBody() == null || method.getBody().getStatements().size() < 2;
            if (!stateless) {
                var touched = Uses.of(type, method);
                var names = uses.computeIfAbsent(method.getName().toString(), name -> new TreeSet<>());
                names.addAll(touched.fields);
                names.addAll(touched.calls);
            }
        }
        uses.forEach((name, touched) -> {
            if (!touched.isEmpty()) {
                parent.put(name, name);
            }
        });
        link();
    }

    int stateful() {
        return parent.size();
    }

    private void link() {
        var owner = new HashMap<String, String>();
        for (var name : new TreeSet<>(parent.keySet())) {
            for (var used : uses.get(name)) {
                if (parent.containsKey(used)) {
                    union(name, used);
                } else if (owner.containsKey(used)) {
                    union(name, owner.get(used));
                } else if (!uses.containsKey(used)) {
                    owner.put(used, name);
                }
            }
        }
    }

    private void union(String a, String b) {
        parent.put(find(a), find(b));
    }

    private String find(String name) {
        var root = name;
        while (!parent.get(root).equals(root)) {
            root = parent.get(root);
        }
        return root;
    }

    List<List<String>> groups() {
        var byRoot = new TreeMap<String, List<String>>();
        for (var name : new TreeSet<>(parent.keySet())) {
            byRoot.computeIfAbsent(find(name), root -> new ArrayList<>()).add(name);
        }
        var out = new ArrayList<>(byRoot.values());
        out.sort(Comparator.comparing(group -> group.get(0)));
        return out;
    }
}
