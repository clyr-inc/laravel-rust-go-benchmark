use std::collections::BTreeMap;

use laravel::prelude::*;
use serde::Serialize;
use serde_json::json;

use crate::models::User;

#[derive(Serialize)]
struct DomainCount {
    domain: String,
    count: usize,
}

#[derive(Serialize)]
struct SummaryResponse {
    total_users: usize,
    domain_count: usize,
    domains: Vec<DomainCount>,
}

pub fn routes(route: &mut Router) {
    route.get("/version", async || Json(json!({ "laravel": laravel::VERSION })));
    route.get("/ping", async || Json(json!({ "ok": true })));
    route.get("/users", users_index);
    route.get("/users/{user}", users_show);
    route.get("/users-summary", users_summary);
}

async fn users_index() -> laravel::Result<Json<Vec<User>>> {
    let users = User::query().order_by(User::id).limit(10).get().await?;

    Ok(Json(users))
}

async fn users_show(Params(id): Params<u64>) -> laravel::Result<Json<User>> {
    let user = User::find_or_fail(id).await?;

    Ok(Json(user))
}

async fn users_summary() -> laravel::Result<Json<SummaryResponse>> {
    let users = User::query().order_by(User::id).limit(1000).get().await?;

    let mut counts: BTreeMap<String, usize> = BTreeMap::new();
    for user in &users {
        if let Some((_, domain)) = user.email.split_once('@') {
            *counts.entry(domain.to_owned()).or_insert(0) += 1;
        }
    }

    let domains: Vec<DomainCount> = counts
        .into_iter()
        .map(|(domain, count)| DomainCount { domain, count })
        .collect();

    Ok(Json(SummaryResponse {
        total_users: users.len(),
        domain_count: domains.len(),
        domains,
    }))
}
