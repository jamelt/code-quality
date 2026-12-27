use std::collections::HashMap;

use ra_ap_syntax::ast::HasName;
use ra_ap_syntax::{AstNode, SyntaxKind as K, SyntaxNode, TextSize, ast};
use serde::Serialize;

use crate::source::{EarlyReturn, Facts, Lines};
use crate::{flow, metrics};

#[derive(Serialize)]
pub struct Import {
    pub module: String,
    pub line: usize,
    pub test: bool,
}

pub fn collect(tree: &SyntaxNode, lines: &Lines, facts: &mut Facts) {
    let mut functions = Vec::new();
    for node in tree.descendants() {
        if local_test(&node) {
            facts.tests.push(lines.span(node.text_range()));
        }
        if let Some(function) = ast::Fn::cast(node.clone()) {
            if let Some(item) = measured_function(&function, lines) {
                functions.push(item);
            }
        }
        collect_imports(&node, lines, &mut facts.imports);
    }
    finish_functions(facts, functions);
}

fn finish_functions(facts: &mut Facts, items: Vec<(metrics::Function, String)>) {
    let mut counts = HashMap::new();
    for (item, _) in &items {
        *counts.entry(item.qualname.clone()).or_insert(0) += 1;
    }
    for (mut item, condition) in items {
        if counts[&item.qualname] > 1 && !condition.is_empty() {
            item.qualname.push_str(&format!(" [{condition}]"));
        }
        for span in item.early.drain(..) {
            facts.early_returns.push(EarlyReturn {
                span,
                function: item.qualname.clone(),
                test: item.test,
            });
        }
        facts.functions.push(item);
    }
}

fn measured_function(function: &ast::Fn, lines: &Lines) -> Option<(metrics::Function, String)> {
    let name = function.name()?;
    let body = function.body()?;
    let syntax = function.syntax();
    let mut facts = metrics::measure(&body, name.text(), lines);
    let span = lines.span(syntax.text_range());
    facts.qualname = qualified(syntax, name.text());
    facts.name = name.text().into();
    facts.line = lines.at(name.syntax().text_range().start());
    facts.start = span.line;
    facts.end = span.end;
    facts.test = is_test(syntax);
    facts.exempt = trait_impl(syntax);
    if let Some(params) = function.param_list() {
        facts.params = params.params().count();
        if !facts.exempt {
            facts.flags = bool_flags(&body, params);
        }
    }
    let conditions = syntax
        .ancestors()
        .flat_map(attributes)
        .filter(|attr| {
            attr.simple_name()
                .is_some_and(|name| name == "cfg" || name == "cfg_attr")
        })
        .map(|attr| flow::compact(attr.syntax()))
        .collect::<Vec<_>>()
        .join(" ");
    Some((facts, conditions))
}

fn qualified(node: &SyntaxNode, name: &str) -> String {
    let mut parts = vec![name.to_owned()];
    parts.extend(node.ancestors().skip(1).filter_map(qualifier));
    parts.reverse();
    parts.join("::")
}

fn qualifier(node: SyntaxNode) -> Option<String> {
    match node.kind() {
        K::MODULE => Some(ast::Module::cast(node)?.name()?.text().into()),
        K::FN => Some(ast::Fn::cast(node)?.name()?.text().into()),
        K::TRAIT => Some(ast::Trait::cast(node)?.name()?.text().into()),
        K::IMPL => {
            let implementation = ast::Impl::cast(node)?;
            let receiver = flow::compact(implementation.self_ty()?.syntax());
            Some(match implementation.trait_() {
                Some(contract) => format!("<{receiver} as {}>", flow::compact(contract.syntax())),
                None => receiver,
            })
        }
        _ => None,
    }
}

fn trait_impl(node: &SyntaxNode) -> bool {
    node.parent()
        .and_then(|parent| parent.parent())
        .and_then(ast::Impl::cast)
        .is_some_and(|item| item.trait_().is_some())
}

fn bool_flags(body: &ast::BlockExpr, params: ast::ParamList) -> Vec<String> {
    let owned = owned_nodes(body.syntax());
    let picks: Vec<_> = owned.iter().filter_map(selection).collect();
    let bindings: Vec<_> = owned
        .iter()
        .cloned()
        .filter_map(ast::IdentPat::cast)
        .filter_map(|binding| binding.name())
        .map(|name| name.text().to_string())
        .collect();
    params
        .params()
        .filter_map(bool_param)
        .filter(|name| !bindings.contains(name) && picks.iter().any(|expr| checks_name(expr, name)))
        .collect()
}

fn owned_nodes(root: &SyntaxNode) -> Vec<SyntaxNode> {
    let mut nodes = Vec::new();
    let mut walk = root.preorder();
    while let Some(event) = walk.next() {
        if let ra_ap_syntax::WalkEvent::Enter(node) = event {
            if ast::Item::can_cast(node.kind()) || node.kind() == K::TOKEN_TREE {
                walk.skip_subtree();
            } else {
                nodes.push(node);
            }
        }
    }
    nodes
}

fn bool_param(param: ast::Param) -> Option<String> {
    if flow::compact(param.ty()?.syntax()) != "bool" {
        return None;
    }
    let ast::Pat::IdentPat(binding) = param.pat()? else {
        return None;
    };
    Some(binding.name()?.text().into())
}

fn selection(node: &SyntaxNode) -> Option<ast::Expr> {
    match ast::Expr::cast(node.clone())? {
        ast::Expr::IfExpr(branch) => branch.condition(),
        ast::Expr::WhileExpr(poll) => poll.condition(),
        ast::Expr::MatchExpr(choice) if choice.match_arm_list()?.arms().any(|arm| {
            matches!(arm.pat(), Some(ast::Pat::LiteralPat(literal)) if literal.literal().is_some_and(|literal| matches!(literal.kind(), ast::LiteralKind::Bool(_))))
        }) => choice.expr(),
        _ => None,
    }
}

fn checks_name(expr: &ast::Expr, name: &str) -> bool {
    match expr {
        ast::Expr::PathExpr(path) => flow::compact(path.syntax()) == name,
        ast::Expr::ParenExpr(group) => group.expr().is_some_and(|one| checks_name(&one, name)),
        ast::Expr::PrefixExpr(prefix) => {
            prefix.op_kind() == Some(ast::UnaryOp::Not)
                && prefix.expr().is_some_and(|one| checks_name(&one, name))
        }
        ast::Expr::BinExpr(binary) => {
            matches!(binary.op_kind(), Some(ast::BinaryOp::LogicOp(_)))
                && [binary.lhs(), binary.rhs()]
                    .into_iter()
                    .flatten()
                    .any(|one| checks_name(&one, name))
        }
        _ => false,
    }
}

fn attributes(node: SyntaxNode) -> impl Iterator<Item = ast::Attr> {
    node.children().filter_map(ast::Attr::cast)
}

fn is_test(node: &SyntaxNode) -> bool {
    node.ancestors().any(|ancestor| local_test(&ancestor))
}

pub fn local_test(node: &SyntaxNode) -> bool {
    attributes(node.clone()).any(|attr| {
        if let Some(name) = attr.as_simple_atom() {
            return name == "test";
        }
        let Some(ast::Meta::CfgMeta(cfg)) = attr.meta() else {
            return false;
        };
        cfg.cfg_predicate().is_some_and(|predicate| {
            cfg_value(&predicate, false) == Some(false)
                && cfg_value(&predicate, true) != Some(false)
        })
    })
}

// Evaluate test while leaving target and feature predicates unknown.
fn cfg_value(predicate: &ast::CfgPredicate, test: bool) -> Option<bool> {
    match predicate {
        ast::CfgPredicate::CfgAtom(atom) if atom.eq_token().is_none() => {
            match flow::compact(atom.syntax()).as_str() {
                "test" => Some(test),
                "true" => Some(true),
                "false" => Some(false),
                _ => None,
            }
        }
        ast::CfgPredicate::CfgComposite(group) => {
            let values: Vec<_> = group
                .cfg_predicates()
                .map(|part| cfg_value(&part, test))
                .collect();
            reduce_cfg(group.keyword()?.text(), &values)
        }
        _ => None,
    }
}

fn reduce_cfg(operator: &str, values: &[Option<bool>]) -> Option<bool> {
    match (operator, values) {
        ("not", [inner]) => inner.map(|value| !value),
        ("all", _) if values.contains(&Some(false)) => Some(false),
        ("all", _) if values.iter().all(|value| *value == Some(true)) => Some(true),
        ("any", _) if values.contains(&Some(true)) => Some(true),
        ("any", _) if values.iter().all(|value| *value == Some(false)) => Some(false),
        _ => None,
    }
}

fn collect_imports(node: &SyntaxNode, lines: &Lines, imports: &mut Vec<Import>) {
    if let Some(use_item) = ast::Use::cast(node.clone()) {
        if let Some(tree) = use_item.use_tree() {
            let mut paths = Vec::new();
            flatten(tree, "", &mut paths);
            let test = is_test(node);
            imports.extend(paths.into_iter().map(|(module, pos)| Import {
                module,
                line: lines.at(pos),
                test,
            }));
        }
    } else if let Some(declaration) = ast::ExternCrate::cast(node.clone()) {
        if let Some(name) = declaration.name_ref() {
            imports.push(Import {
                module: name.text().into(),
                line: lines.at(name.syntax().text_range().start()),
                test: is_test(node),
            });
        }
    }
}

fn flatten(tree: ast::UseTree, prefix: &str, paths: &mut Vec<(String, TextSize)>) {
    let suffix = tree
        .path()
        .map_or_else(String::new, |path| flow::compact(path.syntax()));
    let mut path = match (prefix, suffix.as_str()) {
        ("", _) => suffix.trim_start_matches("::").to_owned(),
        (_, "" | "self") => prefix.to_owned(),
        (_, _) => format!("{prefix}::{suffix}"),
    };
    if let Some(group) = tree.use_tree_list() {
        for entry in group.use_trees() {
            flatten(entry, &path, paths);
        }
        return;
    }
    if tree.star_token().is_some() {
        path.push_str("::*");
    }
    let module = path
        .split("::")
        .map(|part| part.strip_prefix("r#").unwrap_or(part))
        .collect::<Vec<_>>()
        .join("::");
    paths.push((module, tree.syntax().text_range().start()));
}
