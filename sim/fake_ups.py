# Gerçek rapora birebir uyan sahte UPS: bilinmeyen komutu yansıtır, aküyü hücre başına verir.
# Senaryo ./mode dosyasından okunur: line | outage | sag | swell
import os, pty, tty, time, random

master, slave = pty.openpty()
tty.setraw(slave)
print(os.ttyname(slave), flush=True)
log = open('./received.log', 'w')
beeper = False
test_until = 0
cell = 2.32
buf = b''

def mode():
    try:
        return open('./mode').read().strip()
    except Exception:
        return 'line'

while True:
    d = os.read(master, 64)
    buf += d
    while b'\r' in buf:
        cmd, buf = buf.split(b'\r', 1)
        c = cmd.decode(errors='replace')
        log.write(c + '\n'); log.flush()
        m = mode()
        now = time.time()
        if c == 'Q1':
            load = 36 + random.randint(-3, 4)
            testing = now < test_until
            onbatt = m == 'outage'
            if onbatt:
                cell = max(1.75, cell - 0.004)
                v_in = 0.0
            elif testing:
                cell = max(2.02, cell - 0.06)
                v_in = 222.6 + random.uniform(-0.3, 0.3)
            else:
                cell = min(2.32, cell + 0.01)
                v_in = {'sag': 196.0, 'swell': 258.0}.get(m, 222.7) + random.uniform(-0.4, 0.4)
            bits = ('1' if onbatt else '0') + '0000' + ('1' if testing else '0') + '0' + ('1' if beeper else '0')
            r = '(%05.1f 120.0 %05.1f %03d %04.1f %.2f %04.1f %s' % (v_in, 219.3 + random.uniform(-0.2, 0.2), load, 50.0 if not onbatt else 50.0, cell, 22.0 + random.random(), bits)
        elif c == 'F':
            r = '#220.0 004 24.00 50.0'
        elif c == 'I':
            r = '#                           V009B003D0'
        elif c == 'T':
            test_until = now + 10
            continue  # Megatec: cevapsız
        elif c == 'Q':
            beeper = not beeper
            continue
        else:
            r = c  # yankı
        time.sleep(0.2)
        os.write(master, (r + '\r').encode())
