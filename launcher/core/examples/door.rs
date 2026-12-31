//! The door alone, for `TestRelayMesh` of services/fleet: it proves that this and the relay understand
//! each other. `door SITE SERVER` with the session in SESSION prints the address for the game.

use modkitsu_core::{modkitsu::ModKitsu, relay::Door, secrets::Secrets};

#[tokio::main(flavor = "current_thread")]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut args = std::env::args().skip(1);
    let (site, server) = args.next().zip(args.next()).ok_or("door SITE SERVER")?;
    let secrets = Secrets::in_memory();
    secrets.set("modkitsu-session", &std::env::var("SESSION")?);
    let site = ModKitsu {
        client: reqwest::Client::new(),
        site,
        secrets,
    };
    let door = Door::open(&site, &server).await?;
    println!("{}", door.address()?);
    match door.keep(&site).await {}
}
