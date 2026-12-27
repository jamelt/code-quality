use ra_ap_syntax::{AstNode, Edition, SourceFile, SyntaxKind, SyntaxNode, TextRange, TextSize};
use serde::Serialize;

use crate::{items, metrics};

#[derive(Default, Serialize)]
pub struct Facts {
    pub file: String,
    pub lines: usize,
    pub code_lines: usize,
    pub generated: bool,
    pub test: bool,
    pub error: Option<ParseError>,
    pub functions: Vec<metrics::Function>,
    pub imports: Vec<items::Import>,
    pub early_returns: Vec<EarlyReturn>,
    pub tests: Vec<Span>,
}

#[derive(Debug, Serialize)]
pub struct ParseError {
    pub line: usize,
    pub msg: String,
}

#[derive(Clone, Serialize)]
pub struct Span {
    pub line: usize,
    pub end: usize,
    pub from: usize,
    pub to: usize,
}

#[derive(Serialize)]
pub struct EarlyReturn {
    pub span: Span,
    pub function: String,
    pub test: bool,
}

pub struct Lines {
    starts: Vec<usize>,
    code: Vec<bool>,
    comments: Vec<bool>,
}

impl Lines {
    fn new(source: &str) -> Self {
        let starts: Vec<_> = std::iter::once(0)
            .chain(source.match_indices('\n').map(|(pos, _)| pos + 1))
            .collect();
        let flags = vec![false; starts.len() + 1];
        Self {
            starts,
            code: flags.clone(),
            comments: flags,
        }
    }

    pub fn at(&self, pos: TextSize) -> usize {
        self.starts
            .partition_point(|start| *start <= usize::from(pos))
    }

    pub fn span(&self, range: TextRange) -> Span {
        let from = usize::from(range.start());
        let to = usize::from(range.end());
        let last = to.saturating_sub(1).max(from);
        Span {
            line: self.at(range.start()),
            end: self.starts.partition_point(|start| *start <= last),
            from,
            to,
        }
    }

    fn collect(&mut self, syntax: &SyntaxNode, facts: &mut Facts) {
        let mut header = true;
        for token in syntax
            .descendants_with_tokens()
            .filter_map(|element| element.into_token())
        {
            let span = self.span(token.text_range());
            match token.kind() {
                SyntaxKind::WHITESPACE | SyntaxKind::SHEBANG => {}
                SyntaxKind::COMMENT => {
                    self.comments[span.line..=span.end].fill(true);
                    facts.generated |= header && generated(token.text());
                }
                _ => {
                    self.code[span.line..=span.end].fill(true);
                    header = false;
                }
            }
        }
        facts.code_lines = self.code.iter().filter(|line| **line).count();
    }

    pub fn body_length(&self, start: usize, end: usize) -> (usize, usize) {
        let start = start + 1;
        let raw = end.saturating_sub(start);
        let comment_only = (start..end)
            .filter(|line| self.comments[*line] && !self.code[*line])
            .count();
        (raw, raw - comment_only)
    }
}

pub fn measure(file: &str, source: &str, edition: u16) -> Facts {
    let mut facts = Facts {
        file: file.into(),
        lines: source.lines().count(),
        ..Facts::default()
    };
    let (parsed, edition) = parse(source, edition);
    let tree = parsed.tree();
    let mut lines = Lines::new(source);
    facts.test = items::local_test(tree.syntax());
    lines.collect(tree.syntax(), &mut facts);
    if let Some(error) = parsed.errors().first() {
        facts.error = Some(ParseError {
            line: lines.at(error.range().start()).clamp(1, facts.lines.max(1)),
            msg: format!("Rust {edition:?}: {error}"),
        });
    } else {
        items::collect(tree.syntax(), &lines, &mut facts);
    }
    facts
}

fn parse(source: &str, edition: u16) -> (ra_ap_syntax::Parse<SourceFile>, Edition) {
    let modern = Edition::Edition2024;
    let selected = match edition {
        2015 => Edition::Edition2015,
        2018 => Edition::Edition2018,
        2021 => Edition::Edition2021,
        _ => modern,
    };
    let parsed = SourceFile::parse(source, selected);
    if edition == 0 && !parsed.errors().is_empty() {
        for older in [
            Edition::Edition2021,
            Edition::Edition2018,
            Edition::Edition2015,
        ] {
            let attempt = SourceFile::parse(source, older);
            if attempt.errors().is_empty() {
                return (attempt, older);
            }
        }
    }
    (parsed, selected)
}

fn generated(comment: &str) -> bool {
    let lower = comment.to_ascii_lowercase();
    (lower.contains("generated") && lower.contains("do not edit")) || lower.contains("@generated")
}
