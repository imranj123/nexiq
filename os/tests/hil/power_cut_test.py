import importlib.util
import json
import os
import random
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("power_cut", os.path.join(HERE, "power_cut.py"))
pc = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pc)


def status(boot_status="good", state="booted", booted="B"):
    return json.dumps({"booted": booted, "slots": [
        {"rootfs.0": {"state": "inactive", "boot_status": "good"}},
        {"rootfs.1": {"state": state, "boot_status": boot_status}}]})


class Judge(unittest.TestCase):
    def test_a_good_booted_slot_with_systemd_running_is_good(self):
        self.assertEqual(pc.judge(status(), "running\n", "console=ttyAMA0 rauc.slot=B"), ("good", "slot B"))

    def test_bad_outcomes_say_why(self):
        self.assertEqual(pc.judge(status("bad"), "running", "")[0], "bad")
        self.assertIn("degraded", pc.judge(status(), "degraded", "")[1])
        self.assertEqual(pc.judge("not json", "running", "")[1], "rauc status unreadable")
        self.assertEqual(pc.judge(status(state="inactive"), "running", "")[1], "no booted slot")

    def test_recovery_is_its_own_outcome(self):
        self.assertEqual(pc.judge(None, "", "console=ttyAMA0 rauc.external nexiq.recovery=1")[0], "recovery")


class FakeConsole:
    def __init__(self, comes_back=True):
        self.comes_back, self.commands = comes_back, []

    def write(self, text):
        self.commands.append(text)

    def wait(self, pattern, timeout):
        return b"login: " if self.comes_back else None

    def run(self, command, timeout=30):
        self.commands.append(command)
        if command.startswith("rauc status"):
            return status()
        if command.startswith("systemctl"):
            return "running"
        return ""


class FakeRelay:
    def __init__(self):
        self.events = []

    def off(self):
        self.events.append("off")

    def on(self):
        self.events.append("on")


class Cycle(unittest.TestCase):
    def test_a_cycle_installs_cuts_restores_and_checks(self):
        console, relay, slept = FakeConsole(), FakeRelay(), []
        row = pc.cycle(1, console, relay, "/run/stick/x.raucb", 120, 180, random.Random(1), slept.append)
        self.assertEqual(relay.events, ["off", "on"])
        self.assertTrue(console.commands[0].startswith("(rauc install /run/stick/x.raucb"))
        self.assertTrue(0 <= slept[0] <= 120 and slept[1] == 3, slept)
        self.assertEqual(row["outcome"], "good")

    def test_a_screen_that_does_not_come_back_is_bad(self):
        row = pc.cycle(7, FakeConsole(comes_back=False), FakeRelay(), "/b", 10, 1, random.Random(2), lambda s: None)
        self.assertEqual((row["outcome"], row["detail"]), ("bad", "no login: did not come back"))

    def test_cut_points_spread_across_the_window(self):
        rng, points = random.Random(3), []
        for _ in range(200):
            slept = []
            pc.cycle(1, FakeConsole(), FakeRelay(), "/b", 120, 180, rng, slept.append)
            points.append(slept[0])
        self.assertLess(min(points), 15)
        self.assertGreater(max(points), 105)


if __name__ == "__main__":
    unittest.main()
