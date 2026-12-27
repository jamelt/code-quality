import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** A type's methods and the sibling methods each calls, for the stepdown rule. */
final class Units {
    private Units() {
    }

    static List<Map<String, Object>> of(SourceFile source, ClassFacts type, String name) {
        var out = new ArrayList<Map<String, Object>>();
        for (var method : type.methods) {
            if (method.getBody() == null) {
                continue;
            }
            var unit = new LinkedHashMap<String, Object>();
            int at = source.methodName(method.getName().toString(), method, method.getModifiers());
            unit.put("name", name + "." + method.getName());
            unit.put("line", source.line(at));
            unit.put("end", source.line(source.end(method) - 1));
            unit.put("calls", Uses.of(type, method).calls.stream().map(call -> name + "." + call).toList());
            out.add(unit);
        }
        return out;
    }
}
