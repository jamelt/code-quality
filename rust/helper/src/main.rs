mod flow;
mod items;
mod metrics;
mod source;
#[cfg(test)]
mod tests;

use std::io::{self, BufRead, Write};

use serde::{Deserialize, Serialize};

const PROTOCOL: u32 = 1;

#[derive(Deserialize)]
struct Request {
    version: u32,
    file: String,
    edition: u16,
    source: String,
}

#[derive(Serialize)]
struct Response {
    version: u32,
    #[serde(flatten)]
    facts: source::Facts,
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    if std::env::args().nth(1).as_deref() == Some("--version") {
        println!("code-quality-rust-helper {PROTOCOL}");
        return Ok(());
    }
    let mut out = io::BufWriter::new(io::stdout().lock());
    for line in io::stdin().lock().lines() {
        let request: Request = serde_json::from_str(&line?)?;
        if request.version != PROTOCOL {
            return Err("unsupported code-quality Rust helper protocol".into());
        }
        let facts = source::measure(&request.file, &request.source, request.edition);
        serde_json::to_writer(
            &mut out,
            &Response {
                version: PROTOCOL,
                facts,
            },
        )?;
        out.write_all(b"\n")?;
    }
    out.flush()?;
    Ok(())
}
