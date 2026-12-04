// Minimal ZIP reader/writer for .lvs snapshots.
//
// Read supports store (method 0) and deflate (method 8). Write uses store: a
// snapshot is normally small but may approach 24 MB, so trading compression
// for zero dependencies is still the right trade here. This runs in Cloudflare
// Workers (Pages Functions), which provides DecompressionStream but no ZIP
// library.

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let crc = i;
    for (let j = 0; j < 8; j++) {
      crc = crc & 1 ? 0xedb88320 ^ (crc >>> 1) : crc >>> 1;
    }
    table[i] = crc >>> 0;
  }
  return table;
})();

export function crc32(data) {
  let crc = 0xffffffff;
  for (let i = 0; i < data.length; i++) {
    crc = CRC_TABLE[(crc ^ data[i]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

const MAX_FILES = 64;
const MAX_TOTAL = 32 * 1024 * 1024;

function findEOCD(bytes) {
  if (bytes.length < 22) return -1;
  const min = Math.max(0, bytes.length - 22 - 0xffff);
  for (let i = bytes.length - 22; i >= min; i--) {
    if (bytes[i] !== 0x50 || bytes[i + 1] !== 0x4b || bytes[i + 2] !== 0x05 || bytes[i + 3] !== 0x06) continue;
    // The archive comment is the final field, so the only real EOCD is the one
    // whose comment length reaches the end of the buffer. A "PK\x05\x06" inside
    // file data or inside the comment itself must not be mistaken for one.
    const commentLen = bytes[i + 20] | (bytes[i + 21] << 8);
    if (i + 22 + commentLen === bytes.length) return i;
  }
  return -1;
}

export async function readZip(input) {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
  const eocd = findEOCD(bytes);
  if (eocd < 0) throw new Error("不是有效的 ZIP 文件");
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const count = view.getUint16(eocd + 10, true);
  const cdOffset = view.getUint32(eocd + 16, true);
  if (count > MAX_FILES) throw new Error(`快照文件过多（${count}）`);

  const files = new Map();
  let offset = cdOffset;
  let total = 0;
  for (let i = 0; i < count; i++) {
    if (offset + 46 > bytes.length || view.getUint32(offset, true) !== 0x02014b50) {
      throw new Error("ZIP 目录损坏");
    }
    const method = view.getUint16(offset + 10, true);
    const crc = view.getUint32(offset + 16, true);
    const compSize = view.getUint32(offset + 20, true);
    const size = view.getUint32(offset + 24, true);
    const nameLen = view.getUint16(offset + 28, true);
    const extraLen = view.getUint16(offset + 30, true);
    const commentLen = view.getUint16(offset + 32, true);
    const localOffset = view.getUint32(offset + 42, true);
    if (offset + 46 + nameLen > bytes.length) throw new Error("ZIP 目录损坏");
    const name = new TextDecoder().decode(bytes.subarray(offset + 46, offset + 46 + nameLen));
    offset += 46 + nameLen + extraLen + commentLen;

    if (!name || name.includes("..") || name.startsWith("/")) {
      throw new Error(`快照内含不安全的路径：${name}`);
    }
    if (files.has(name)) {
      throw new Error(name === "manifest.json" ? "快照内重复 manifest.json" : `快照内重复文件：${name}`);
    }
    if (localOffset + 30 > bytes.length || view.getUint32(localOffset, true) !== 0x04034b50) {
      throw new Error("ZIP 文件头损坏");
    }
    const localNameLen = view.getUint16(localOffset + 26, true);
    const localExtraLen = view.getUint16(localOffset + 28, true);
    const dataStart = localOffset + 30 + localNameLen + localExtraLen;
    const dataEnd = dataStart + compSize;
    if (dataEnd > bytes.length) throw new Error("ZIP 文件被截断");
    let content;
    if (method === 0) {
      content = bytes.slice(dataStart, dataEnd);
    } else if (method === 8) {
      // A deflate entry may expand far past its central-directory size (and far
      // past the whole-archive budget). Bound the output by whichever limit is
      // smaller and abort as soon as it is crossed.
      const budget = MAX_TOTAL - total;
      if (budget <= 0) throw new Error("快照过大");
      const declaredLimit = size + 1;
      const limit = Math.min(budget, declaredLimit);
      const overflow = declaredLimit <= budget ? `文件大小不符：${name}` : "快照过大";
      content = await inflateRaw(bytes.subarray(dataStart, dataEnd), limit, overflow);
    } else {
      throw new Error(`不支持的压缩方式：${method}`);
    }
    if (content.length !== size) throw new Error(`文件大小不符：${name}`);
    if (crc32(content) !== crc) throw new Error(`文件校验失败：${name}`);
    total += content.length;
    if (total > MAX_TOTAL) throw new Error("快照过大");
    files.set(name, content);
  }
  return files;
}

async function inflateRaw(data, limit, overflowMessage) {
  const stream = new ReadableStream({
    start(controller) {
      controller.enqueue(data);
      controller.close();
    },
  });
  const inflated = stream.pipeThrough(new DecompressionStream("deflate-raw"));
  const reader = inflated.getReader();
  const chunks = [];
  let total = 0;
  for (;;) {
    let result;
    try {
      result = await reader.read();
    } catch {
      // A corrupt deflate stream rejects with a TypeError that often has an
      // empty message; surface a readable error instead.
      throw new Error("快照解压失败");
    }
    const { done, value } = result;
    if (done) break;
    total += value.length;
    // Stop a decompression bomb before it fills memory: a tiny deflate stream
    // can expand to gigabytes, so bound the output while reading it.
    if (total > limit) {
      await reader.cancel().catch(() => {});
      throw new Error(overflowMessage);
    }
    chunks.push(value);
  }
  const out = new Uint8Array(total);
  let pos = 0;
  for (const chunk of chunks) {
    out.set(chunk, pos);
    pos += chunk.length;
  }
  return out;
}

export function writeZip(files) {
  // DOS date 0 means month 0 / day 0, which some unzip tools reject. Use
  // 1980-01-01 (year 0, month 1, day 1) instead; it is valid and deterministic,
  // and does not affect the CRC or contents.
  const dosTime = 0;
  const dosDate = (1 << 5) | 1;
  const names = [...files.keys()].sort();
  const localParts = [];
  const centralParts = [];
  let offset = 0;
  for (const name of names) {
    const content = files.get(name);
    const nameBytes = new TextEncoder().encode(name);
    const crc = crc32(content);

    const local = new Uint8Array(30 + nameBytes.length);
    const lv = new DataView(local.buffer);
    lv.setUint32(0, 0x04034b50, true);
    lv.setUint16(4, 20, true);
    lv.setUint16(6, 0, true);
    lv.setUint16(8, 0, true);
    lv.setUint16(10, dosTime, true);
    lv.setUint16(12, dosDate, true);
    lv.setUint32(14, crc, true);
    lv.setUint32(18, content.length, true);
    lv.setUint32(22, content.length, true);
    lv.setUint16(26, nameBytes.length, true);
    lv.setUint16(28, 0, true);
    local.set(nameBytes, 30);
    localParts.push(local, content);

    const cd = new Uint8Array(46 + nameBytes.length);
    const cv = new DataView(cd.buffer);
    cv.setUint32(0, 0x02014b50, true);
    cv.setUint16(4, 20, true);
    cv.setUint16(6, 20, true);
    cv.setUint16(8, 0, true);
    cv.setUint16(10, 0, true);
    cv.setUint16(12, dosTime, true);
    cv.setUint16(14, dosDate, true);
    cv.setUint32(16, crc, true);
    cv.setUint32(20, content.length, true);
    cv.setUint32(24, content.length, true);
    cv.setUint16(28, nameBytes.length, true);
    cv.setUint16(30, 0, true);
    cv.setUint16(32, 0, true);
    cv.setUint16(34, 0, true);
    cv.setUint16(36, 0, true);
    cv.setUint32(38, 0, true);
    cv.setUint32(42, offset, true);
    cd.set(nameBytes, 46);
    centralParts.push(cd);

    offset += local.length + content.length;
  }

  const cdSize = centralParts.reduce((n, part) => n + part.length, 0);
  const eocd = new Uint8Array(22);
  const ev = new DataView(eocd.buffer);
  ev.setUint32(0, 0x06054b50, true);
  ev.setUint16(4, 0, true);
  ev.setUint16(6, 0, true);
  ev.setUint16(8, names.length, true);
  ev.setUint16(10, names.length, true);
  ev.setUint32(12, cdSize, true);
  ev.setUint32(16, offset, true);
  ev.setUint16(20, 0, true);

  const all = [...localParts, ...centralParts, eocd];
  const out = new Uint8Array(all.reduce((n, part) => n + part.length, 0));
  let pos = 0;
  for (const part of all) {
    out.set(part, pos);
    pos += part.length;
  }
  return out;
}