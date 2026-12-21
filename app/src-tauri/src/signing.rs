//! Ed25519 signatures made by `tools/sign.py`, over the update manifest
//! (`version.json.sig`).
//!
//! A signature file holds the base64 signature over the exact bytes of the
//! signed file, optionally preceded by `#` comment lines. Keys are base64 of
//! the 32-byte public key.

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SigError {
    /// The public key isn't base64 of a valid 32-byte Ed25519 key.
    BadKey,
    /// The signature file doesn't contain a base64 64-byte signature.
    BadSignatureFile,
    /// The signature doesn't match the file and key.
    Mismatch,
}

/// `<file>.sig` next to the manifest at `url`, keeping any query string.
pub fn signature_url(url: &reqwest::Url) -> reqwest::Url {
    let mut u = url.clone();
    let path = format!("{}.sig", u.path());
    u.set_path(&path);
    u
}

fn decode_key(public_key: &str) -> Option<ed25519_dalek::VerifyingKey> {
    use base64::Engine as _;
    let bytes: [u8; 32] = base64::engine::general_purpose::STANDARD.decode(public_key.trim()).ok()?.try_into().ok()?;
    ed25519_dalek::VerifyingKey::from_bytes(&bytes).ok()
}

/// Check `data` against the contents of a `.sig` file and a base64 public key.
pub fn verify(public_key: &str, data: &[u8], sig_file: &[u8]) -> Result<(), SigError> {
    use base64::Engine as _;
    let key = decode_key(public_key).ok_or(SigError::BadKey)?;
    let text = String::from_utf8_lossy(sig_file);
    let line = text.lines().map(str::trim).rfind(|l| !l.is_empty() && !l.starts_with('#')).unwrap_or("");
    let sig: [u8; 64] = base64::engine::general_purpose::STANDARD
        .decode(line)
        .ok()
        .and_then(|s| s.try_into().ok())
        .ok_or(SigError::BadSignatureFile)?;
    key.verify_strict(data, &ed25519_dalek::Signature::from_bytes(&sig)).map_err(|_| SigError::Mismatch)
}

#[cfg(test)]
pub mod tests {
    use super::*;

    // Made with tools/sign.py from the seed bytes 0..32.
    pub const PUB: &str = "A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=";
    pub const SIG: &str = "4oaVgKs2izxbnTLAlT2pkh6LvzAus0oA3bWnFEqhj2bKngQoQM8xELlSobUw7kyHkchxzQ54MVi3PuJKqrk6AQ==";
    pub const MSG: &[u8] = b"{\"version\":\"9.9.9\"}\n";

    #[test]
    fn verifies_signatures() {
        assert_eq!(verify(PUB, MSG, format!("{SIG}\n").as_bytes()), Ok(()));
        assert_eq!(verify(PUB, MSG, format!("# comment\n{SIG}").as_bytes()), Ok(()));
        assert_eq!(verify(PUB, b"{\"version\":\"6.6.6\"}\n", SIG.as_bytes()), Err(SigError::Mismatch));
        assert_eq!(verify(PUB, MSG, b"not base64"), Err(SigError::BadSignatureFile));
        assert_eq!(verify("AAAA", MSG, SIG.as_bytes()), Err(SigError::BadKey));
    }

    #[test]
    fn signature_sits_next_to_the_file() {
        let u = reqwest::Url::parse("https://github.com/o/r/releases/latest/download/version.json").unwrap();
        assert_eq!(signature_url(&u).as_str(), "https://github.com/o/r/releases/latest/download/version.json.sig");
        let u = reqwest::Url::parse("https://cdn.example/v.json?x=1").unwrap();
        assert_eq!(signature_url(&u).as_str(), "https://cdn.example/v.json.sig?x=1");
    }
}
