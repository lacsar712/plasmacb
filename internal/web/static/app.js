async function fetchJSON(url, opts) {
  const res = await fetch(url, opts);
  return res.json();
}

async function refreshStatus() {
  const status = await fetchJSON("/v1/status");
  document.getElementById("status").textContent = JSON.stringify(status, null, 2);

  const profiles = status.profile && status.profile.profiles ? status.profile.profiles : {};
  const box = document.getElementById("profiles");
  box.innerHTML = "";
  Object.entries(profiles).forEach(([room, prof]) => {
    const div = document.createElement("div");
    div.className = "room-card";
    div.innerHTML = `<strong>${room}</strong><br/>mean ${prof.meanPlasmaGy.toFixed(2)} Gy/min · energy ${prof.energyMeV} MeV`;
    box.appendChild(div);
  });

  const alarms = await fetchJSON("/v1/alarms");
  const list = document.getElementById("alarms");
  list.innerHTML = "";
  (alarms || []).forEach((a) => {
    const li = document.createElement("li");
    li.textContent = `${a.code}: ${a.message}`;
    list.appendChild(li);
  });
}

document.getElementById("btn-refresh").addEventListener("click", refreshStatus);
document.getElementById("btn-estop").addEventListener("click", async () => {
  await fetchJSON("/v1/estop", { method: "POST" });
  refreshStatus();
});
document.getElementById("btn-clear").addEventListener("click", async () => {
  await fetchJSON("/v1/estop/clear", { method: "POST" });
  refreshStatus();
});

refreshStatus();
setInterval(refreshStatus, 5000);
