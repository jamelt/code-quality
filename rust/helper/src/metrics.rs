use ra_ap_syntax::{AstNode, SyntaxKind as K, SyntaxNode, ast};
use serde::Serialize;

use crate::flow;
use crate::source::{Lines, Span};

#[derive(Default, Serialize)]
pub struct Function {
    pub qualname: String,
    pub name: String,
    pub line: usize,
    pub start: usize,
    pub end: usize,
    pub test: bool,
    pub exempt: bool,
    pub params: usize,
    pub flags: Vec<String>,
    pub cognitive: usize,
    pub cyclo: usize,
    pub statements: usize,
    pub lines: usize,
    pub raw_lines: usize,
    pub nestif: Vec<IfChain>,
    #[serde(skip)]
    pub early: Vec<Span>,
}

#[derive(Serialize)]
pub struct IfChain {
    pub line: usize,
    pub end: usize,
    pub value: usize,
}

pub fn measure(body: &ast::BlockExpr, name: &str, lines: &Lines) -> Function {
    let span = lines.span(body.syntax().text_range());
    let (raw_lines, body_lines) = lines.body_length(span.line, span.end);
    let mut facts = Function {
        cyclo: 1,
        lines: body_lines,
        raw_lines,
        ..Function::default()
    };
    let mut scan = Scan {
        facts: &mut facts,
        lines,
        name,
        recurses: false,
    };
    scan.visit(body.syntax(), 0);
    facts
}

struct Scan<'a> {
    facts: &'a mut Function,
    lines: &'a Lines,
    name: &'a str,
    recurses: bool,
}

impl Scan<'_> {
    fn visit(&mut self, node: &SyntaxNode, depth: usize) {
        if ast::Item::can_cast(node.kind()) || node.kind() == K::TOKEN_TREE {
            return;
        }
        self.statements(node);
        self.recursion(node);
        let inside = match node.kind() {
            K::IF_EXPR => self.branch(node, depth),
            K::FOR_EXPR | K::WHILE_EXPR | K::LOOP_EXPR | K::LET_ELSE => self.decision(depth),
            K::MATCH_EXPR => {
                self.facts.cognitive += depth + 1;
                depth + 1
            }
            K::MATCH_ARM | K::MATCH_GUARD | K::TRY_EXPR => self.match_or_try(node, depth),
            K::BIN_EXPR => {
                self.boolean(node);
                depth
            }
            K::BREAK_EXPR | K::CONTINUE_EXPR => {
                self.facts.cognitive +=
                    usize::from(node.children().any(|child| child.kind() == K::LIFETIME));
                depth
            }
            K::CLOSURE_EXPR => depth + 1,
            K::BLOCK_EXPR
                if node
                    .children_with_tokens()
                    .any(|child| child.kind() == K::ASYNC_KW) =>
            {
                depth + 1
            }
            _ => depth,
        };
        for child in node.children() {
            self.visit(&child, inside);
        }
    }

    fn statements(&mut self, node: &SyntaxNode) {
        match node.kind() {
            K::LET_STMT | K::EXPR_STMT | K::MATCH_ARM => self.facts.statements += 1,
            K::STMT_LIST => {
                let list = ast::StmtList::cast(node.clone()).unwrap();
                self.facts.statements += usize::from(list.tail_expr().is_some());
            }
            _ => {}
        }
    }

    fn decision(&mut self, depth: usize) -> usize {
        self.facts.cognitive += depth + 1;
        self.facts.cyclo += 1;
        depth + 1
    }

    fn branch(&mut self, node: &SyntaxNode, depth: usize) -> usize {
        let branch = ast::IfExpr::cast(node.clone()).unwrap();
        let parent = flow::containing_if(&branch);
        let else_if = matches!(&parent, Some(parent) if matches!(parent.else_branch(), Some(ast::ElseBranch::IfExpr(other)) if other == branch));
        if !else_if && parent.is_none() {
            let span = self.lines.span(node.text_range());
            self.facts.nestif.push(IfChain {
                line: span.line,
                end: span.end,
                value: flow::nesting(&branch, 0),
            });
        }
        if flow::redundant_else(&branch) {
            self.facts.early.push(self.lines.span(node.text_range()));
        }
        self.facts.cognitive += usize::from(matches!(
            branch.else_branch(),
            Some(ast::ElseBranch::Block(_))
        ));
        if else_if {
            self.facts.cyclo += 1;
            self.facts.cognitive += 1;
            return depth;
        }
        self.decision(depth)
    }

    fn match_or_try(&mut self, node: &SyntaxNode, depth: usize) -> usize {
        if let Some(arm) = ast::MatchArm::cast(node.clone()) {
            let wildcard = matches!(arm.pat(), Some(ast::Pat::WildcardPat(_)));
            self.facts.cyclo += usize::from(!wildcard || arm.guard().is_some());
        } else {
            self.facts.cyclo += 1;
            if node.kind() == K::MATCH_GUARD {
                self.facts.cognitive += depth + 1;
            }
        }
        depth
    }

    fn boolean(&mut self, node: &SyntaxNode) {
        let Some(run) = flow::boolean_run(node) else {
            return;
        };
        self.facts.cyclo += 1;
        self.facts.cognitive += usize::from(run);
    }

    fn recursion(&mut self, node: &SyntaxNode) {
        if !self.recurses && flow::self_call(node, self.name) {
            self.recurses = true;
            self.facts.cognitive += 1;
        }
    }
}
