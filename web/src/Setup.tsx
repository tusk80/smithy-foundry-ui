import { useEffect, useState } from "react";
import { api } from "./api";
import type { Setup } from "./types";
import { Glyph, Spinner } from "./bits";
import { APP } from "./name";

const mb = (n: number) => `${(n / 1e6).toFixed(n < 1e7 ? 1 : 0)} MB`;

/** "windows/amd64" as people say it. */
function machine(platform: string) {
  const [os, arch] = platform.split("/");
  const name = { windows: "Windows", darwin: "macOS", linux: "Linux" }[os] ?? os;
  return arch === "arm64" && os === "darwin" ? `${name} (Apple silicon)` : name;
}

/**
 * Smithy needs Foundry's anvil to fork a chain. When this computer has none, this page offers to
 * download it: what, from where, how it is checked and where it goes are all said before the
 * click, and the download's progress after it.
 */
export function SetupPage({ initial, onReady }: { initial: Setup; onReady: () => void }) {
  const [s, setS] = useState(initial);
  const [error, setError] = useState<string>();
  const downloading = s.status === "downloading";

  useEffect(() => {
    if (!downloading) return;
    const t = setInterval(() => {
      api.setup().then(
        (next) => {
          setS(next);
          if (!next.needed) onReady();
        },
        (e) => setError((e as Error).message),
      );
    }, 400);
    return () => clearInterval(t);
  }, [downloading, onReady]);

  const start = () => {
    setError(undefined);
    api.startSetup().then(
      (next) => {
        setS(next);
        if (!next.needed) onReady();
      },
      (e) => setError((e as Error).message),
    );
  };

  const share = s.total > 0 ? Math.min(100, (s.done / s.total) * 100) : 0;
  return (
    <div className="start setup">
      <h1>One thing first: Anvil</h1>
      <p className="lead">
        {APP} runs its private copy of the chain with Anvil, from Foundry's free, open-source toolkit. It isn't on this
        computer yet.
      </p>

      {s.archive ? (
        <>
          <ul className="setup__facts">
            <li>
              <Glyph name="file" />
              <span>
                Downloads Foundry {s.version} for {machine(s.platform)} (about 130 MB) from{" "}
                <a href="https://github.com/foundry-rs/foundry/releases" target="_blank" rel="noreferrer">
                  Foundry's official releases
                </a>{" "}
                on GitHub.
              </span>
            </li>
            <li>
              <Glyph name="check" />
              <span>
                Checks it against the SHA-256 checksum Foundry publishes with it, and refuses it if it differs.
              </span>
            </li>
            <li>
              <Glyph name="folder" />
              <span>
                Keeps only Anvil and Forge (which builds your own code), in <code className="mono">{s.dir}</code>, and
                deletes the rest of the download.
              </span>
            </li>
          </ul>

          {downloading ? (
            <div className="setup__progress" role="status">
              <div className="setup__bar" aria-hidden="true">
                <span style={{ width: `${share}%` }} />
              </div>
              <span className="hint">
                <Spinner /> {s.total > 0 ? `${mb(s.done)} of ${mb(s.total)}` : "Starting the download…"}
                {s.total > 0 && s.done >= s.total && " · checking and unpacking"}
              </span>
            </div>
          ) : (
            <button type="button" className="run run--wide" onClick={start}>
              {s.status === "failed" ? "Try again" : "Download Anvil"}
              <Glyph name="enter" />
            </button>
          )}
        </>
      ) : (
        <p className="alert">
          Foundry has no ready-made download for this computer ({s.platform}). Install it from{" "}
          <a href="https://getfoundry.sh" target="_blank" rel="noreferrer">
            getfoundry.sh
          </a>
          , then start {APP} again.
        </p>
      )}

      {(s.status === "failed" || error) && (
        <p className="alert" role="alert">
          {s.error || error}
        </p>
      )}

      <p className="hint">
        Already use Foundry? Make sure <code className="mono">anvil</code> is on your PATH, or put it next to {APP},
        then start {APP} again. Install Foundry yourself from{" "}
        <a href="https://getfoundry.sh" target="_blank" rel="noreferrer">
          getfoundry.sh
        </a>
        .
      </p>
    </div>
  );
}
