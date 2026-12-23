mod rain;

use rain::RainGauge;

/// Measuring once a minute lets the battery last through the winter.
const INTERVAL_MS: u32 = 60_000;

fn main() {
    let mut rain = RainGauge::default();
    loop {
        radio::wake();
        radio::send(&Report {
            rain_mm: rain.take(),
            wind_kmh: anemometer::read(),
        });
        radio::sleep();
        clock::deep_sleep_ms(INTERVAL_MS);
    }
}
