// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The agent chat panel's way to a model provider (web/app/src/agent/). The
//! page builds each request without a key and hands it here; Rust adds the
//! key from the operating system's keychain and makes the HTTPS call, so
//! the key never reaches the page and the page's CSP still allows only
//! IPC. A key is stored for one origin (scheme, host and port) and sent only
//! to that origin, only on the path its provider's API uses, with only the
//! headers that API needs: the page cannot turn a request into a way to
//! send the key anywhere else.

use std::collections::BTreeMap;
use std::time::Duration;

use serde::{Deserialize, Serialize};

use crate::Refusal;

/// The keychain service the keys are filed under; each key's account is
/// the origin it is for.
pub const KEYCHAIN_SERVICE: &str = "com.c65llc.gantry.agent";

/// The longest a key may be, in bytes; real keys are far shorter.
const MAX_KEY: usize = 4096;
/// The largest request body the page may send and response body Rust reads.
const MAX_BODY: usize = 32 << 20;
/// How long one model turn may take.
const TIMEOUT: Duration = Duration::from_secs(600);

/// Where keys are kept: the keychain, or a map in the tests.
pub trait KeyStore: Send + Sync {
    fn get(&self, account: &str) -> Result<Option<String>, String>;
    fn set(&self, account: &str, key: &str) -> Result<(), String>;
    fn delete(&self, account: &str) -> Result<(), String>;
}

/// Keychain is the operating system's own: Keychain on macOS, Credential
/// Manager on Windows, the Secret Service on Linux.
pub struct Keychain;

impl Keychain {
    fn entry(account: &str) -> Result<keyring::Entry, String> {
        keyring::Entry::new(KEYCHAIN_SERVICE, account).map_err(|e| e.to_string())
    }
}

impl KeyStore for Keychain {
    fn get(&self, account: &str) -> Result<Option<String>, String> {
        match Self::entry(account)?.get_password() {
            Ok(key) => Ok(Some(key)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(e) => Err(e.to_string()),
        }
    }

    fn set(&self, account: &str, key: &str) -> Result<(), String> {
        Self::entry(account)?
            .set_password(key)
            .map_err(|e| e.to_string())
    }

    fn delete(&self, account: &str) -> Result<(), String> {
        match Self::entry(account)?.delete_credential() {
            Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
            Err(e) => Err(e.to_string()),
        }
    }
}

/// A request as the page sends it: web/app's ProviderRequest.
#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct AgentRequest {
    pub kind: String,
    pub base_url: String,
    pub path: String,
    pub headers: BTreeMap<String, String>,
    pub body: serde_json::Value,
}

/// A provider's answer: its status and JSON body (or its text, under "error").
#[derive(Debug, Clone, PartialEq, Serialize)]
pub struct AgentResponse {
    pub status: u16,
    pub body: serde_json::Value,
}

/// A request ready to send, key and all.
#[derive(Debug, Clone, PartialEq)]
pub struct Planned {
    pub url: String,
    pub headers: Vec<(String, String)>,
    pub body: Vec<u8>,
}

fn refusal(message: String) -> Refusal {
    Refusal::new("AgentError", message)
}

/// origin is base_url's origin, the account its key is filed under, once
/// base_url is seen to be https, or http to this machine, with no user,
/// password, query or fragment.
pub fn origin(base_url: &str) -> Result<String, Refusal> {
    let url = reqwest::Url::parse(base_url).map_err(|_| {
        refusal(format!(
            "{base_url:?} is not a URL; give the provider's API address, such as https://api.openai.com/v1."
        ))
    })?;
    let host = url.host_str().unwrap_or("");
    let local = matches!(host, "localhost" | "127.0.0.1" | "[::1]");
    let ok_scheme = url.scheme() == "https" || (url.scheme() == "http" && local);
    if !ok_scheme {
        return Err(refusal(format!(
            "{} is not https; Gantry sends keys only over https, or to a model server on this machine.",
            url.origin().ascii_serialization()
        )));
    }
    if !url.username().is_empty()
        || url.password().is_some()
        || url.query().is_some()
        || url.fragment().is_some()
    {
        return Err(refusal(
            "The API address must not hold a user name, password, query or fragment.".into(),
        ));
    }
    Ok(url.origin().ascii_serialization())
}

/// The path each provider's request goes to, under its base URL.
fn api_path(kind: &str) -> Option<&'static str> {
    match kind {
        "anthropic" => Some("/v1/messages"),
        "openai" => Some("/chat/completions"),
        _ => None,
    }
}

/// The headers the page may set, besides the key's, which Rust sets.
const PAGE_HEADERS: [&str; 3] = ["content-type", "anthropic-version", "anthropic-beta"];

/// plan checks req and makes it a request with key added: the provider's
/// own path, the page's allowed headers, and the key's header.
pub fn plan(req: &AgentRequest, key: &str) -> Result<Planned, Refusal> {
    origin(&req.base_url)?;
    let path = api_path(&req.kind).ok_or_else(|| {
        refusal(format!(
            "{:?} is not a provider the agent panel knows.",
            req.kind
        ))
    })?;
    if req.path != path {
        return Err(refusal(format!(
            "A {} request goes to {path}, not {:?}.",
            req.kind, req.path
        )));
    }
    let mut headers = Vec::new();
    for (name, value) in &req.headers {
        let lower = name.to_ascii_lowercase();
        if !PAGE_HEADERS.contains(&lower.as_str()) {
            return Err(refusal(format!(
                "The page may not set the {name:?} header."
            )));
        }
        headers.push((lower, value.clone()));
    }
    if req.kind == "anthropic" {
        headers.push(("x-api-key".into(), key.into()));
    } else {
        headers.push(("authorization".into(), format!("Bearer {key}")));
    }
    let body = serde_json::to_vec(&req.body)
        .map_err(|e| refusal(format!("The request could not be encoded: {e}")))?;
    if body.len() > MAX_BODY {
        return Err(refusal("The request is too large to send.".into()));
    }
    Ok(Planned {
        url: format!("{}{path}", req.base_url.trim_end_matches('/')),
        headers,
        body,
    })
}

/// check_key refuses an empty, oversized or multi-line key.
pub fn check_key(key: &str) -> Result<(), Refusal> {
    if key.trim().is_empty() {
        return Err(refusal("Paste an API key from your provider.".into()));
    }
    if key.len() > MAX_KEY || key.chars().any(char::is_control) {
        return Err(refusal(
            "That does not look like an API key: it is too long or holds line breaks.".into(),
        ));
    }
    Ok(())
}

/// parse_body reads a response body as JSON, or keeps its text under "error".
pub fn parse_body(bytes: &[u8]) -> serde_json::Value {
    if bytes.is_empty() {
        return serde_json::Value::Null;
    }
    serde_json::from_slice(bytes).unwrap_or_else(|_| {
        let text = String::from_utf8_lossy(&bytes[..bytes.len().min(500)]).into_owned();
        serde_json::json!({ "error": text })
    })
}

/// Agent is the panel's state: where the keys are and the HTTP client.
pub struct Agent {
    keys: Box<dyn KeyStore>,
    client: std::sync::OnceLock<reqwest::Client>,
}

impl Agent {
    pub fn new(keys: Box<dyn KeyStore>) -> Self {
        Self {
            keys,
            client: std::sync::OnceLock::new(),
        }
    }

    pub fn has_key(&self, base_url: &str) -> Result<bool, Refusal> {
        let account = origin(base_url)?;
        self.keys
            .get(&account)
            .map(|k| k.is_some())
            .map_err(|e| refusal(format!("Could not read the keychain: {e}")))
    }

    pub fn set_key(&self, base_url: &str, key: &str) -> Result<(), Refusal> {
        let account = origin(base_url)?;
        check_key(key)?;
        self.keys
            .set(&account, key.trim())
            .map_err(|e| refusal(format!("Could not save the key in the keychain: {e}")))
    }

    pub fn delete_key(&self, base_url: &str) -> Result<(), Refusal> {
        let account = origin(base_url)?;
        self.keys
            .delete(&account)
            .map_err(|e| refusal(format!("Could not remove the key from the keychain: {e}")))
    }

    /// prepare looks up the key for req's origin and plans the request.
    pub fn prepare(&self, req: &AgentRequest) -> Result<Planned, Refusal> {
        let account = origin(&req.base_url)?;
        let key = self
            .keys
            .get(&account)
            .map_err(|e| refusal(format!("Could not read the keychain: {e}")))?
            .ok_or_else(|| {
                refusal(format!(
                    "No API key is saved for {account}: open the agent's settings and paste one."
                ))
            })?;
        plan(req, &key)
    }

    fn client(&self) -> Result<&reqwest::Client, Refusal> {
        if let Some(c) = self.client.get() {
            return Ok(c);
        }
        if rustls::crypto::CryptoProvider::get_default().is_none() {
            // The provider tauri-plugin-updater installs for its own checks
            // (deprecated in rustls only for lacking post-quantum key
            // exchange), so the app runs one TLS stack. Installing fails only
            // if another thread installed one meanwhile, which is as good.
            #[allow(deprecated)]
            let _ = rustls::crypto::ring::default_provider().install_default();
        }
        let c = reqwest::Client::builder()
            .timeout(TIMEOUT)
            .redirect(reqwest::redirect::Policy::none())
            .user_agent(concat!("Gantry/", env!("CARGO_PKG_VERSION")))
            .build()
            .map_err(|e| refusal(format!("Could not start the HTTP client: {e}")))?;
        Ok(self.client.get_or_init(|| c))
    }

    /// send makes the request and reads the answer, up to MAX_BODY.
    pub async fn send(&self, req: &AgentRequest) -> Result<AgentResponse, Refusal> {
        let planned = self.prepare(req)?;
        let mut builder = self.client()?.post(&planned.url).body(planned.body);
        for (name, value) in &planned.headers {
            builder = builder.header(name, value);
        }
        let mut res = builder.send().await.map_err(|e| {
            refusal(format!(
                "Could not reach {}: {e}. Check the address and your connection.",
                origin(&req.base_url).unwrap_or_default()
            ))
        })?;
        let status = res.status().as_u16();
        let mut bytes = Vec::new();
        while let Some(chunk) = res
            .chunk()
            .await
            .map_err(|e| refusal(format!("The answer was cut off: {e}")))?
        {
            if bytes.len() + chunk.len() > MAX_BODY {
                return Err(refusal("The provider's answer is too large.".into()));
            }
            bytes.extend_from_slice(&chunk);
        }
        Ok(AgentResponse {
            status,
            body: parse_body(&bytes),
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::Mutex;

    #[derive(Default)]
    struct MapStore(Mutex<BTreeMap<String, String>>);

    impl KeyStore for MapStore {
        fn get(&self, account: &str) -> Result<Option<String>, String> {
            Ok(self.0.lock().unwrap().get(account).cloned())
        }
        fn set(&self, account: &str, key: &str) -> Result<(), String> {
            self.0.lock().unwrap().insert(account.into(), key.into());
            Ok(())
        }
        fn delete(&self, account: &str) -> Result<(), String> {
            self.0.lock().unwrap().remove(account);
            Ok(())
        }
    }

    struct Broken;

    impl KeyStore for Broken {
        fn get(&self, _: &str) -> Result<Option<String>, String> {
            Err("locked".into())
        }
        fn set(&self, _: &str, _: &str) -> Result<(), String> {
            Err("locked".into())
        }
        fn delete(&self, _: &str) -> Result<(), String> {
            Err("locked".into())
        }
    }

    fn request(kind: &str, base: &str, path: &str) -> AgentRequest {
        AgentRequest {
            kind: kind.into(),
            base_url: base.into(),
            path: path.into(),
            headers: BTreeMap::from([("content-type".into(), "application/json".into())]),
            body: serde_json::json!({"model": "m"}),
        }
    }

    #[test]
    fn origin_accepts_https_and_local_http_only() {
        assert_eq!(
            origin("https://api.openai.com/v1").unwrap(),
            "https://api.openai.com"
        );
        assert_eq!(
            origin("http://localhost:11434/v1").unwrap(),
            "http://localhost:11434"
        );
        assert_eq!(
            origin("http://127.0.0.1:1234").unwrap(),
            "http://127.0.0.1:1234"
        );
        for bad in [
            "http://example.com",
            "nope",
            "https://u:p@example.com",
            "https://example.com/?a=1",
            "https://example.com/#x",
            "file:///etc/passwd",
        ] {
            assert_eq!(origin(bad).unwrap_err().name, "AgentError", "{bad}");
        }
    }

    #[test]
    fn plan_adds_the_key_in_each_providers_header() {
        let a = plan(
            &request("anthropic", "https://api.anthropic.com/", "/v1/messages"),
            "k",
        )
        .unwrap();
        assert_eq!(a.url, "https://api.anthropic.com/v1/messages");
        assert!(a.headers.contains(&("x-api-key".into(), "k".into())));
        assert_eq!(a.body, br#"{"model":"m"}"#);
        let o = plan(
            &request("openai", "https://api.openai.com/v1", "/chat/completions"),
            "k",
        )
        .unwrap();
        assert_eq!(o.url, "https://api.openai.com/v1/chat/completions");
        assert!(o
            .headers
            .contains(&("authorization".into(), "Bearer k".into())));
    }

    #[test]
    fn plan_refuses_other_paths_kinds_and_headers() {
        assert!(plan(&request("anthropic", "https://x.com", "/v1/files"), "k").is_err());
        assert!(plan(&request("other", "https://x.com", "/v1/messages"), "k").is_err());
        let mut r = request("openai", "https://x.com", "/chat/completions");
        r.headers
            .insert("Authorization".into(), "Bearer mine".into());
        assert!(plan(&r, "k").is_err());
        let mut r = request("anthropic", "https://x.com", "/v1/messages");
        r.headers.insert("Anthropic-Beta".into(), "b".into());
        assert!(plan(&r, "k")
            .unwrap()
            .headers
            .contains(&("anthropic-beta".into(), "b".into())));
        let mut big = request("openai", "https://x.com", "/chat/completions");
        big.body = serde_json::Value::String("x".repeat(MAX_BODY));
        assert!(plan(&big, "k").is_err());
    }

    #[test]
    fn keys_are_filed_by_origin_and_used_only_there() {
        let agent = Agent::new(Box::new(MapStore::default()));
        let base = "https://api.openai.com/v1";
        assert!(!agent.has_key(base).unwrap());
        assert!(agent.set_key(base, "  ").is_err());
        assert!(agent.set_key(base, "a\nb").is_err());
        assert!(agent.set_key(base, &"x".repeat(MAX_KEY + 1)).is_err());
        agent.set_key(base, " sk-1 ").unwrap();
        assert!(agent.has_key("https://api.openai.com/other").unwrap());
        let p = agent
            .prepare(&request("openai", base, "/chat/completions"))
            .unwrap();
        assert!(p
            .headers
            .contains(&("authorization".into(), "Bearer sk-1".into())));
        let elsewhere = agent
            .prepare(&request(
                "openai",
                "https://evil.example/v1",
                "/chat/completions",
            ))
            .unwrap_err();
        assert!(elsewhere
            .message
            .contains("No API key is saved for https://evil.example"));
        agent.delete_key(base).unwrap();
        assert!(!agent.has_key(base).unwrap());
    }

    #[test]
    fn a_broken_keychain_is_a_refusal_that_says_so() {
        let agent = Agent::new(Box::new(Broken));
        let base = "https://api.anthropic.com";
        assert!(agent.has_key(base).unwrap_err().message.contains("locked"));
        assert!(agent
            .set_key(base, "k")
            .unwrap_err()
            .message
            .contains("locked"));
        assert!(agent
            .delete_key(base)
            .unwrap_err()
            .message
            .contains("locked"));
        assert!(agent
            .prepare(&request("anthropic", base, "/v1/messages"))
            .is_err());
    }

    #[test]
    fn parse_body_reads_json_or_keeps_text() {
        assert_eq!(parse_body(b""), serde_json::Value::Null);
        assert_eq!(parse_body(br#"{"a":1}"#), serde_json::json!({"a": 1}));
        assert_eq!(
            parse_body(b"Bad Gateway"),
            serde_json::json!({"error": "Bad Gateway"})
        );
    }

    #[test]
    fn requests_with_unknown_fields_are_refused() {
        let r: Result<AgentRequest, _> = serde_json::from_value(serde_json::json!({
            "kind": "openai", "baseUrl": "https://x", "path": "/chat/completions",
            "headers": {}, "body": {}, "key": "smuggled"
        }));
        assert!(r.is_err());
    }
}
