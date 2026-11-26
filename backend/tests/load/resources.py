"""Sample the four services during the workload, using the same local Docker context as Compose."""
import concurrent.futures
import subprocess
import sys
import threading


def size(value):
    units = {"B": 1, "kB": 1000, "MB": 1000**2, "GB": 1000**3,
             "KiB": 1024, "MiB": 1024**2, "GiB": 1024**3}
    for unit in sorted(units, key=len, reverse=True):
        if value.endswith(unit):
            return float(value[:-len(unit)]) * units[unit]
    raise ValueError("unsupported Docker stats unit")


def snapshot(services):
    output = subprocess.check_output(
        ["docker", "stats", "--no-stream", "--format",
         "{{.ID}} {{.CPUPerc}} {{.MemUsage}} {{.NetIO}}", *services],
        text=True, timeout=12)
    samples = {}
    for row in output.splitlines():
        cid, cpu, memory, _, _limit, rx, _, tx = row.split()
        samples[cid] = (float(cpu.rstrip("%")), size(memory), size(rx), size(tx))
    if set(samples) != set(services):
        raise ValueError("incomplete Docker stats snapshot")
    return samples


def run():
    compose = ["docker", "compose", "--env-file", "/dev/null"]
    services = {}
    for name in ("api", "worker", "postgres", "mailpit"):
        container = subprocess.check_output([*compose, "ps", "-q", name], text=True).strip()
        if len(container) != 64:
            raise ValueError(f"expected one running {name} container")
        services[container[:12]] = name
    done = threading.Event()
    records = [snapshot(services)]

    def sample():
        while not done.is_set():
            records.append(snapshot(services))

    with concurrent.futures.ThreadPoolExecutor(max_workers=1) as executor:
        sampler = executor.submit(sample)
        try:
            status = subprocess.run([*compose, "exec", "-T", "pilot", "/tmp/pilot", sys.argv[1]], check=False, timeout=110).returncode
        finally:
            done.set()
        sampler.result()
    records.append(snapshot(services))
    if len(records) < 4:
        raise ValueError("insufficient Docker stats snapshots")
    for cid, name in services.items():
        values = [sample[cid] for sample in records]
        peak_cpu = max(v[0] for v in values)
        peak_mib = max(v[1] for v in values) / 1024**2
        rx = (values[-1][2] - values[0][2]) / 1000**2
        tx = (values[-1][3] - values[0][3]) / 1000**2
        if min(rx, tx) < 0:
            raise ValueError("Docker network counter reset")
        print(f"service={name} snapshots={len(values)} max_cpu_pct={peak_cpu:.2f} "
              f"max_ram_MiB={peak_mib:.2f} rx_delta_MB={rx:.3f} tx_delta_MB={tx:.3f}")

    return status


if __name__ == "__main__":
    sys.exit(run())
