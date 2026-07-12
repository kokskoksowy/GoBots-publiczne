const fs = require("fs");
const path = require("path");

const baseDir = process.cwd();
const targetDir = path.join(baseDir, "api", "protocol");
const pcDir = path.join(baseDir,"Extractor","pc");

const keepVersions = new Set([
  "1.21.1",
  "1.21.2",
  "1.21.3",
  "1.21.4",
  "1.21.5",
  "1.21.6",
  "1.21.7",
  "1.21.8",
  "1.21.9",
  "1.21.10",
  "1.21.11",
  "26.1.2"
]);

function makeEmptyDirection() {
  return {
    out: {},
    in: {},
  };
}

function hexProtocol(id) {
  return `0x${Number(id).toString(16).padStart(2, "0")}`;
}

function extractBuild(typeNode, types) {
  if (typeof typeNode === "string") {
    return [typeNode];
  }

  if (!Array.isArray(typeNode) || typeNode.length === 0) {
    return [];
  }

  const [kind, value] = typeNode;

  switch (kind) {
    case "container":
      if (!Array.isArray(value)) return [];
      return value.flatMap((field) => extractBuild(field.type, types));

    case "option":
      return extractBuild(value, types);

    case "array":
      return extractBuild(value?.type, types);

    case "switch":
      return [];

    case "mapper":
      return extractBuild(value?.type, types);

    default:
      if (typeof value === "string") {
        return [value];
      }
      if (Array.isArray(value)) {
        return value.flatMap((entry) => extractBuild(entry?.type ?? entry, types));
      }
      return [kind];
  }
}

function transformDirection(direction) {
  const output = {};
  const types = direction?.types ?? {};
  const packetDef = types.packet;

  if (!Array.isArray(packetDef) || packetDef[0] !== "container") {
    return output;
  }

  const fields = packetDef[1] || [];
  const nameField = fields.find((field) => field.name === "name");
  const paramsField = fields.find((field) => field.name === "params");

  const mappings = nameField?.type?.[1]?.mappings ?? {};
  const packetTypes = paramsField?.type?.[1]?.fields ?? {};

  const entries = Object.entries(mappings).sort(
    ([a], [b]) => Number(a) - Number(b)
  );

  for (const [protocolId, packetName] of entries) {
    const refName = packetTypes[packetName];
    const packetType = typeof refName === "string" ? types[refName] : null;
    output[packetName] = {
      protocol: hexProtocol(protocolId),
      build: extractBuild(packetType, types),
    };
  }

  return output;
}

function renderTranslateGo(versionPairs) {
  const sorted = [...versionPairs].sort((a, b) => a.protocol - b.protocol);
  const stringToProtocol = sorted
    .map(({ minecraftVersion, protocol }) => `\t${JSON.stringify(minecraftVersion)}: ${protocol},`)
    .join("\n");
  const protocolToString = sorted
    .map(({ minecraftVersion, protocol }) => `\t${protocol}: ${JSON.stringify(minecraftVersion)},`)
    .join("\n");

  return `package protocol

var stringToProtocol = map[string]int{
${stringToProtocol}
}

var protocolToString = map[int]string{
${protocolToString}
}

func StringToProtocol(version string) int {
\tif protocol, ok := stringToProtocol[version]; ok {
\t\treturn protocol
\t}

\treturn -1
}

func ProtocolToString(protocol int) string {
\tif version, ok := protocolToString[protocol]; ok {
\t\treturn version
\t}

\treturn ""
}
`;
}

function makeCompatibilityStore() {
  return {
    status: { out: {}, in: {} },
    login: { out: {}, in: {} },
    configuration: { out: {}, in: {} },
    play: { out: {}, in: {} },
  };
}

function addCompatibilityEntry(store, section, direction, packetName, version, build) {
  const bucket = store[section][direction];
  if (!bucket[packetName]) {
    bucket[packetName] = [];
  }

  const buildKey = JSON.stringify(build);
  let entry = bucket[packetName].find((item) => JSON.stringify(item.build) === buildKey);
  if (!entry) {
    entry = {
      versions: [],
      build: Array.isArray(build) ? build : [],
    };
    bucket[packetName].push(entry);
  }

  entry.versions.push(version);
}

function finalizeCompatibilityStore(store) {
  for (const section of Object.keys(store)) {
    for (const direction of Object.keys(store[section])) {
      for (const packetName of Object.keys(store[section][direction])) {
        const entries = store[section][direction][packetName];
        for (const entry of entries) {
          entry.versions.sort((a, b) => b - a);
        }
        entries.sort((a, b) => Math.max(...b.versions) - Math.max(...a.versions));
      }
    }
  }
}

function transformBlocks(blocksData) {
  if (!Array.isArray(blocksData)) {
    return [];
  }

  return blocksData.map((block) => ({
    id: block.id,
    name: block.name,
    displayName: block.displayName,
    defaultState: block.defaultState,
    minStateId: block.minStateId,
    maxStateId: block.maxStateId,
    boundingBox: block.boundingBox,
  }));
}

function transformCollisions(collisionData, blocksData) {
  const collisions = collisionData?.blocks;
  const shapes = collisionData?.shapes;
  if (!collisions || typeof collisions !== "object") {
    return { blocks: {}, shapes: shapes ?? {} };
  }

  const nameToId = new Map();
  if (Array.isArray(blocksData)) {
    for (const block of blocksData) {
      if (block && typeof block.name === "string" && typeof block.id === "number") {
        nameToId.set(block.name, block.id);
      }
    }
  }

  const out = {};
  for (const [blockName, shape] of Object.entries(collisions)) {
    const blockId = nameToId.get(blockName);
    if (typeof blockId === "number") {
      out[blockId] = shape;
    }
  }

  return { blocks: out, shapes: shapes ?? {} };
}

function stripMetadataKeys(value) {
  if (Array.isArray(value)) {
    return value.map(stripMetadataKeys);
  }

  if (value && typeof value === "object") {
    const result = {};
    for (const [key, child] of Object.entries(value)) {
      if (key === "metadataKeys") continue;
      result[key] = stripMetadataKeys(child);
    }
    return result;
  }

  return value;
}

function compactCollisionBlocksShapes(jsonText) {
  return jsonText.replace(
    /"(\d+)":\s*\[\s*\n\s*(\[[\s\S]*?\])\s*\n\s*\]/g,
    (_, id, inner) => {
      const compactInner = inner.replace(/\s+/g, "");
      return `"${id}": [${compactInner}]`;
    }
  );
}

try {
  fs.mkdirSync(targetDir, { recursive: true });

  if (!fs.existsSync(pcDir)) {
    throw new Error(`Nie znaleziono katalogu: ${pcDir}`);
  }

  const entries = fs.readdirSync(pcDir, { withFileTypes: true });

  const keptFolders = [];
  const translatePairs = [];
  const compatibility = makeCompatibilityStore();

  for (const entry of entries) {
    if (!entry.isDirectory()) continue;
    if (keepVersions.has(entry.name)) {
      keptFolders.push(entry.name);
      continue;
    }

    const dirPath = path.join(pcDir, entry.name);
    fs.rmSync(dirPath, { recursive: true, force: true });
    console.log("Usunieto folder:", dirPath);
  }

  for (const version of keptFolders) {
    const versionPath = path.join(pcDir, version, "version.json");
    const protocolPath = path.join(pcDir, version, "protocol.json");
    const blocksPath = path.join(pcDir, version, "blocks.json");
    const blockCollisionShapesPath = path.join(pcDir, version, "blockCollisionShapes.json");
    const entitiesPath = path.join(pcDir, version, "entities.json");
    const itemsPath = path.join(pcDir, version, "items.json");
    const versionInfo = JSON.parse(fs.readFileSync(versionPath, "utf8"));
    const filePath = path.join(targetDir, `${versionInfo.version}.json`);

    if (!fs.existsSync(protocolPath)) {
      throw new Error(`Nie znaleziono pliku: ${protocolPath}`);
    }
    if (!fs.existsSync(blocksPath)) {
      throw new Error(`Nie znaleziono pliku: ${blocksPath}`);
    }
    if (!fs.existsSync(blockCollisionShapesPath)) {
      throw new Error(`Nie znaleziono pliku: ${blockCollisionShapesPath}`);
    }
    if (!fs.existsSync(entitiesPath)) {
      throw new Error(`Nie znaleziono pliku: ${entitiesPath}`);
    }
    if (!fs.existsSync(itemsPath)) {
      throw new Error(`Nie znaleziono pliku: ${itemsPath}`);
    }

    translatePairs.push({
      minecraftVersion: versionInfo.minecraftVersion,
      protocol: versionInfo.version,
    });

    const protocol = JSON.parse(fs.readFileSync(protocolPath, "utf8"));
    const blocks = JSON.parse(fs.readFileSync(blocksPath, "utf8"));
    const blockCollisionShapes = JSON.parse(
      fs.readFileSync(blockCollisionShapesPath, "utf8")
    );
    const entities = stripMetadataKeys(
      JSON.parse(fs.readFileSync(entitiesPath, "utf8"))
    );
    const items = stripMetadataKeys(
      JSON.parse(fs.readFileSync(itemsPath, "utf8"))
    );
    const processed = {
      status: {
        out: transformDirection(protocol.status?.toServer),
        in: transformDirection(protocol.status?.toClient),
      },
      login: {
        out: transformDirection(protocol.login?.toServer),
        in: transformDirection(protocol.login?.toClient),
      },
      configuration: {
        out: transformDirection(protocol.configuration?.toServer),
        in: transformDirection(protocol.configuration?.toClient),
      },
      play: {
        out: transformDirection(protocol.play?.toServer),
        in: transformDirection(protocol.play?.toClient),
      },
      entities,
      items,
      blocks: transformBlocks(blocks),
      collisions: transformCollisions(blockCollisionShapes, blocks),
    };

    const compatibilitySections = ["status", "login", "configuration", "play"];
    for (const section of compatibilitySections) {
      for (const direction of Object.keys(processed[section])) {
        for (const [packetName, packetInfo] of Object.entries(processed[section][direction])) {
          addCompatibilityEntry(
            compatibility,
            section,
            direction,
            packetName,
            versionInfo.version,
            packetInfo.build
          );
        }
      }
    }

    const processedJson = compactCollisionBlocksShapes(
      JSON.stringify(processed, null, 2)
    );
    fs.writeFileSync(filePath, processedJson);
    console.log("Utworzono:", filePath);
  }

  finalizeCompatibilityStore(compatibility);

  const translatePath = path.join(targetDir, "translate.go");
  fs.writeFileSync(translatePath, renderTranslateGo(translatePairs));
  console.log("Utworzono:", translatePath);

  const compatibilityPath = path.join(targetDir, "compatibility.json");
  fs.writeFileSync(compatibilityPath, JSON.stringify(compatibility, null, 2));
  console.log("Utworzono:", compatibilityPath);

  console.log("Gotowe:", targetDir);
} catch (err) {
  console.error("Blad:", err);
}
