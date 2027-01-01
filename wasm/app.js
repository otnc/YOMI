const byId = (id) => document.getElementById(id);
const extensions = { yomi: "yomi.tsv", "macos-plist": "plist", "macos-additional": "csv" };
// A textarea with a whole system dictionary freezes the page.
const previewLength = 100_000;

let file = null;
let result = null;

function showStatus(text, isError = false) {
  byId("status").textContent = text;
  byId("status").classList.toggle("error", isError);
}

function chooseFile(chosen) {
  file = chosen;
  byId("input-field").hidden = Boolean(file);
  byId("chosen").hidden = !file;
  if (file) byId("chosen-name").textContent = `${file.name} (${Math.ceil(file.size / 1024).toLocaleString()} KB) を変換します。`;
}

function formatLabel(value) {
  return [...byId("to").options].find((option) => option.value === value)?.text ?? value;
}

function showResult(target) {
  const text = result.text ?? "";
  byId("output").value = text.slice(0, previewLength);
  byId("preview-note").hidden = text.length <= previewLength;
  byId("actions").hidden = !result.bytes;
  URL.revokeObjectURL(byId("download").href);
  if (result.bytes) {
    byId("download").href = URL.createObjectURL(new Blob([result.bytes]));
    byId("download").download = `dictionary.${extensions[target] ?? "txt"}`;
  }
  const warnings = result.warnings ?? [];
  byId("warnings").replaceChildren(...warnings.map((warning) => {
    const item = document.createElement("li");
    item.textContent = warning;
    return item;
  }));
  if (result.error) {
    showStatus(`変換できませんでした。入力の形式を確かめてください。(${result.error})`, true);
    return;
  }
  const summary = `${formatLabel(result.format)} から ${formatLabel(target)} へ、${result.entries.toLocaleString()}件を変換しました。`;
  showStatus(warnings.length ? `${summary}警告が${warnings.length}種類あります。` : `${summary}警告はありません。`);
}

byId("converter").addEventListener("submit", async (event) => {
  event.preventDefault();
  const target = byId("to").value;
  byId("convert").disabled = true;
  showStatus("変換しています。");
  try {
    const input = file ? new Uint8Array(await file.arrayBuffer()) : new TextEncoder().encode(byId("input").value);
    // The conversion blocks the page, so let the browser paint the status first.
    await new Promise((resolve) => setTimeout(resolve, 30));
    result = yomiConvert(input, byId("from").value, target);
  } catch (error) {
    result = { error: error.message };
  }
  byId("convert").disabled = false;
  showResult(target);
});

byId("file").addEventListener("change", () => chooseFile(byId("file").files[0] ?? null));
byId("clear-file").addEventListener("click", () => {
  byId("file").value = "";
  chooseFile(null);
  byId("input").focus();
});

// Dropping outside the pane would otherwise make the browser leave the page and open the file.
addEventListener("dragover", (event) => event.preventDefault());
addEventListener("drop", (event) => event.preventDefault());
byId("source").addEventListener("dragover", () => byId("source").classList.add("dropping"));
byId("source").addEventListener("dragleave", () => byId("source").classList.remove("dropping"));
byId("source").addEventListener("drop", (event) => {
  byId("source").classList.remove("dropping");
  if (event.dataTransfer.files.length) {
    byId("file").files = event.dataTransfer.files;
    chooseFile(event.dataTransfer.files[0]);
  }
});

byId("copy").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(result.text);
    showStatus("変換結果をコピーしました。");
  } catch {
    showStatus("コピーできませんでした。「ファイルに保存」を使ってください。", true);
  }
});

byId("theme").addEventListener("click", () => {
  const next = currentTheme() === "dark" ? "light" : "dark";
  applyTheme(next);
  try {
    localStorage.setItem("theme", next);
  } catch {}
});

const go = new Go();
WebAssembly.instantiateStreaming(fetch("yomi.wasm"), go.importObject)
  .then(({ instance }) => {
    go.run(instance);
    byId("convert").textContent = "変換する";
    byId("convert").disabled = false;
    showStatus("形式を選んで「変換する」を押してください。");
  })
  .catch(() => {
    byId("convert").textContent = "使用できません";
    showStatus("変換器を読み込めませんでした。ページを再読み込みしてください。", true);
  });
