//! Worker médias de la plateforme LMS.
//!
//! Premier composant Rust du dépôt, dans le périmètre fixé par l'ADR-002 :
//! il prend du calcul, jamais le métier. Go décide du travail et écrit les
//! faits ; ce worker réclame un travail dans `media.derivative_jobs`, produit
//! les dérivés d'image, les décrit dans `media.derivatives` et rend la main.
//! Il n'écrit aucune table métier et ne porte aucune invariante financière :
//! son indisponibilité dégrade un rendu, jamais une transaction.

mod config;
mod derive;
mod paths;

use std::process::ExitCode;
use std::thread;
use std::time::{Duration, Instant};

use postgres::{Client, NoTls};

use config::Config;

const CLAIM_SQL: &str = "\
UPDATE media.derivative_jobs SET status='running',attempts=attempts+1,claimed_at=CURRENT_TIMESTAMP,\
claimed_by=$1,last_error=NULL,updated_at=CURRENT_TIMESTAMP \
WHERE id=(SELECT id FROM media.derivative_jobs WHERE status='pending' AND (retry_after IS NULL OR retry_after<=CURRENT_TIMESTAMP) ORDER BY retry_after NULLS FIRST,created_at,id FOR UPDATE SKIP LOCKED LIMIT 1) \
RETURNING id::text,source_kind,source_id::text,source_path,requested_widths,attempts";

const COMPLETE_SQL: &str = "\
UPDATE media.derivative_jobs SET status='done',finished_at=CURRENT_TIMESTAMP,last_error=NULL,\
retry_after=NULL,updated_at=CURRENT_TIMESTAMP WHERE id::text=$1";

// Le rejeu est repoussé proportionnellement aux tentatives déjà faites, sinon
// le worker reprend le travail en échec dans la même boucle et épuise ses cinq
// tentatives en quelques millisecondes.
const RETRY_SQL: &str = "\
UPDATE media.derivative_jobs SET status='pending',claimed_at=NULL,claimed_by=NULL,finished_at=NULL,\
last_error=$2,retry_after=CURRENT_TIMESTAMP+(interval '30 seconds'*attempts),\
updated_at=CURRENT_TIMESTAMP WHERE id::text=$1";

const FAIL_SQL: &str = "\
UPDATE media.derivative_jobs SET status='failed',finished_at=CURRENT_TIMESTAMP,last_error=$2,\
updated_at=CURRENT_TIMESTAMP WHERE id::text=$1";

const RECORD_SQL: &str = "\
INSERT INTO media.derivatives(job_id,source_kind,source_id,requested_width,width,height,format,relative_path,byte_size,sha256,produced_by) \
VALUES($1::text::uuid,$2,$3::text::uuid,$4,$5,$6,$7,$8,$9,$10,$11) \
ON CONFLICT (source_kind,source_id,requested_width,format) DO UPDATE SET job_id=EXCLUDED.job_id,width=EXCLUDED.width,\
height=EXCLUDED.height,relative_path=EXCLUDED.relative_path,byte_size=EXCLUDED.byte_size,sha256=EXCLUDED.sha256,\
produced_by=EXCLUDED.produced_by,created_at=CURRENT_TIMESTAMP";

const MAX_ATTEMPTS: i32 = 5;

struct Job {
    id: String,
    source_kind: String,
    source_id: String,
    source_path: String,
    widths: Vec<i32>,
    attempts: i32,
}

fn main() -> ExitCode {
    let configuration = match Config::from_env() {
        Ok(value) => value,
        Err(error) => {
            eprintln!("media-worker: configuration refusée: {error}");
            return ExitCode::from(2);
        }
    };
    if !configuration.source_root.is_dir() {
        eprintln!("media-worker: LMS_MEDIA_SOURCE_ROOT n'est pas un répertoire");
        return ExitCode::from(2);
    }
    if let Err(error) = std::fs::create_dir_all(&configuration.derivative_root) {
        eprintln!("media-worker: LMS_MEDIA_DERIVATIVE_ROOT inutilisable: {error}");
        return ExitCode::from(2);
    }

    let mut client = match Client::connect(&configuration.postgres_url, NoTls) {
        Ok(value) => value,
        Err(error) => {
            eprintln!("media-worker: PostgreSQL indisponible: {error}");
            return ExitCode::from(3);
        }
    };

    println!(
        "media-worker: démarré worker={} max_jobs={} budget_pixels={}",
        configuration.worker_id, configuration.max_jobs, configuration.max_pixels
    );

    let started = Instant::now();
    let mut processed: u32 = 0;
    let mut failed: u32 = 0;
    loop {
        match claim(&mut client, &configuration.worker_id) {
            Err(error) => {
                eprintln!("media-worker: réclamation impossible: {error}");
                return ExitCode::from(3);
            }
            Ok(None) => {
                if configuration.exit_when_idle || configuration.max_jobs > 0 {
                    break;
                }
                thread::sleep(Duration::from_millis(configuration.poll_interval_ms));
            }
            Ok(Some(job)) => {
                match handle(&mut client, &configuration, &job) {
                    Ok(count) => {
                        processed += 1;
                        println!(
                            "media-worker: travail {} terminé, {} dérivé(s) pour {}",
                            job.id, count, job.source_path
                        );
                    }
                    Err(detail) => {
                        failed += 1;
                        let permanent = job.attempts >= MAX_ATTEMPTS;
                        let statement = if permanent { FAIL_SQL } else { RETRY_SQL };
                        let truncated: String = detail.chars().take(2_000).collect();
                        if let Err(error) = client.execute(statement, &[&job.id, &truncated]) {
                            eprintln!(
                                "media-worker: état du travail {} non enregistré: {error}",
                                job.id
                            );
                            return ExitCode::from(3);
                        }
                        eprintln!(
                            "media-worker: travail {} en échec ({}): {}",
                            job.id,
                            if permanent {
                                "définitif"
                            } else {
                                "à rejouer"
                            },
                            truncated
                        );
                    }
                }
                if configuration.max_jobs > 0 && processed + failed >= configuration.max_jobs {
                    break;
                }
            }
        }
    }

    println!(
        "media-worker: arrêt traités={} échecs={} durée_ms={}",
        processed,
        failed,
        started.elapsed().as_millis()
    );
    if failed > 0 {
        return ExitCode::from(1);
    }
    ExitCode::SUCCESS
}

fn claim(client: &mut Client, worker_id: &str) -> Result<Option<Job>, postgres::Error> {
    let rows = client.query(CLAIM_SQL, &[&worker_id])?;
    let Some(row) = rows.into_iter().next() else {
        return Ok(None);
    };
    Ok(Some(Job {
        id: row.get(0),
        source_kind: row.get(1),
        source_id: row.get(2),
        source_path: row.get(3),
        widths: row.get(4),
        attempts: row.get(5),
    }))
}

fn handle(client: &mut Client, configuration: &Config, job: &Job) -> Result<usize, String> {
    let source = paths::resolve_under(&configuration.source_root, &job.source_path)
        .map_err(|error| format!("source refusée: {error}"))?;
    if !source.is_file() {
        return Err(format!("source absente: {}", job.source_path));
    }
    let image =
        derive::decode(&source, configuration.max_pixels).map_err(|error| error.to_string())?;

    let mut produced = 0usize;
    for width in &job.widths {
        if *width <= 0 {
            return Err(format!("largeur demandée invalide: {width}"));
        }
        let requested = *width as u32;
        let relative = paths::derivative_relative_path(
            &job.source_kind,
            &job.source_id,
            requested,
            derive::FORMAT,
        );
        let derivative =
            derive::write_variant(&image, &configuration.derivative_root, &relative, requested)
                .map_err(|error| error.to_string())?;
        client
            .execute(
                RECORD_SQL,
                &[
                    &job.id,
                    &job.source_kind,
                    &job.source_id,
                    &(requested as i32),
                    &(derivative.width as i32),
                    &(derivative.height as i32),
                    &derive::FORMAT,
                    &derivative.relative_path,
                    &(derivative.byte_size as i64),
                    &derivative.sha256,
                    &configuration.worker_id,
                ],
            )
            .map_err(|error| format!("enregistrement du dérivé: {error}"))?;
        produced += 1;
    }

    client
        .execute(COMPLETE_SQL, &[&job.id])
        .map_err(|error| format!("clôture du travail: {error}"))?;
    Ok(produced)
}
