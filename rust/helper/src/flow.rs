use ast::{BinaryOp, ElseBranch, Expr, LogicOp};
use ra_ap_syntax::{AstNode, SyntaxKind as K, SyntaxNode, ast};

// An if chain passes through its branch blocks, stopping at other constructs.
pub fn containing_if(branch: &ast::IfExpr) -> Option<ast::IfExpr> {
    let mut parent = branch.syntax().parent()?;
    for kind in [K::EXPR_STMT, K::STMT_LIST, K::BLOCK_EXPR] {
        if parent.kind() == kind {
            parent = parent.parent()?;
        }
    }
    let outer = ast::IfExpr::cast(parent)?;
    if outer.condition().is_some_and(|expr| {
        expr.syntax()
            .text_range()
            .contains_range(branch.syntax().text_range())
    }) {
        return None;
    }
    Some(outer)
}

pub fn nesting(branch: &ast::IfExpr, depth: usize) -> usize {
    depth + if_blocks(branch, depth)
}

fn if_blocks(branch: &ast::IfExpr, depth: usize) -> usize {
    let body = branch
        .then_branch()
        .map_or(0, |block| nested_block(&block, depth + 1));
    let alternative = match branch.else_branch() {
        Some(ElseBranch::IfExpr(other)) => 1 + if_blocks(&other, depth),
        Some(ElseBranch::Block(other)) => 1 + nested_block(&other, depth + 1),
        None => 0,
    };
    body + alternative
}

fn nested_block(block: &ast::BlockExpr, depth: usize) -> usize {
    let Some(list) = block.stmt_list() else {
        return 0;
    };
    let statements = list.statements().filter_map(|stmt| match stmt {
        ast::Stmt::ExprStmt(expr) => expr.expr(),
        _ => None,
    });
    statements
        .chain(list.tail_expr())
        .map(|expr| match expr {
            Expr::IfExpr(other) => nesting(&other, depth),
            _ => 0,
        })
        .sum()
}

pub fn redundant_else(branch: &ast::IfExpr) -> bool {
    let Some(ElseBranch::Block(other)) = branch.else_branch() else {
        return false;
    };
    let Some(parent) = branch.syntax().parent() else {
        return false;
    };
    let standalone =
        parent.kind() == K::EXPR_STMT || parent.kind() == K::STMT_LIST && block_leaves(&other);
    standalone && branch.then_branch().is_some_and(|body| block_leaves(&body))
}

fn block_leaves(block: &ast::BlockExpr) -> bool {
    if block.label().is_some()
        || block
            .syntax()
            .first_child_or_token()
            .is_some_and(|child| child.kind() == K::ASYNC_KW)
    {
        return false;
    }
    let Some(list) = block.stmt_list() else {
        return false;
    };
    let last = list
        .tail_expr()
        .or_else(|| match list.statements().last()? {
            ast::Stmt::ExprStmt(stmt) => stmt.expr(),
            _ => None,
        });
    match last {
        Some(Expr::ReturnExpr(_) | Expr::BreakExpr(_) | Expr::ContinueExpr(_)) => true,
        Some(Expr::BlockExpr(block)) => block_leaves(&block),
        Some(Expr::IfExpr(branch)) => {
            let alternative = match branch.else_branch() {
                Some(ElseBranch::Block(other)) => block_leaves(&other),
                _ => false,
            };
            alternative && branch.then_branch().is_some_and(|body| block_leaves(&body))
        }
        _ => false,
    }
}

fn logical(node: SyntaxNode) -> Option<LogicOp> {
    match ast::BinExpr::cast(node)?.op_kind()? {
        BinaryOp::LogicOp(op) => Some(op),
        _ => None,
    }
}

// A left-associative run of the same logical operator counts once.
pub fn boolean_run(node: &SyntaxNode) -> Option<bool> {
    let op = logical(node.clone())?;
    let mut previous = ast::BinExpr::cast(node.clone())?.lhs()?;
    while let Expr::ParenExpr(group) = previous {
        previous = group.expr()?;
    }
    Some(logical(previous.syntax().clone()) != Some(op))
}

pub fn self_call(node: &SyntaxNode, name: &str) -> bool {
    match Expr::cast(node.clone()) {
        Some(Expr::CallExpr(call)) => match call.expr() {
            Some(Expr::PathExpr(path)) => path.path().is_some_and(|callee| {
                let spelling = compact(callee.syntax());
                spelling == name || spelling.strip_prefix("Self::") == Some(name)
            }),
            _ => false,
        },
        Some(Expr::MethodCallExpr(call)) => {
            call.name_ref().is_some_and(|method| method.text() == name)
                && call
                    .receiver()
                    .is_some_and(|target| compact(target.syntax()) == "self")
        }
        _ => false,
    }
}

pub fn compact(node: &SyntaxNode) -> String {
    node.descendants_with_tokens()
        .filter_map(|element| element.into_token())
        .filter(|token| !token.kind().is_trivia())
        .map(|token| token.text().to_owned())
        .collect()
}
