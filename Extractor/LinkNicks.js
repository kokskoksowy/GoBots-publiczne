const fs = require("fs");
const path = require("path");

const baseDir = process.cwd();
const proxyPath = path.join(baseDir, "proxy.txt");
const nickPath = path.join(baseDir, "nicki.txt");
const outputPath = path.join(baseDir, "api", "LinkNicks.json");

function readLines(filePath) {
  if (!fs.existsSync(filePath)) {
    throw new Error(`Nie znaleziono pliku: ${filePath}`);
  }

  return fs
    .readFileSync(filePath, "utf8")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

function shuffle(array) {
  const result = [...array];
  for (let i = result.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [result[i], result[j]] = [result[j], result[i]];
  }
  return result;
}

try {
  const proxies = readLines(proxyPath);
  const nicks = [...new Set(readLines(nickPath))];

  if (proxies.length === 0) {
    throw new Error("Brak proxy w proxy.txt");
  }
  if (nicks.length === 0) {
    throw new Error("Brak nickow w nicki.txt");
  }
  if (proxies.length > nicks.length) {
    throw new Error(
      `Za malo nickow dla proxy: proxy=${proxies.length}, nicki=${nicks.length}`
    );
  }

  const shuffledNicks = shuffle(nicks);
  const entries = proxies.map((proxy, index) => {
    return {
      proxy,
      nick: shuffledNicks[index],
    };
  });

  fs.mkdirSync(path.dirname(outputPath), { recursive: true });
  fs.writeFileSync(outputPath, JSON.stringify(entries, null, 2), "utf8");

  console.log(`Utworzono: ${outputPath}`);
  console.log(`Par: ${entries.length}`);
} catch (err) {
  console.error("Blad:", err.message);
  process.exitCode = 1;
}
