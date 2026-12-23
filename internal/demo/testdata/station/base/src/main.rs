mod rain;

use rain::RainGauge;

fn main() {
    let mut rain = RainGauge::default();
    loop {
        radio::send(&Report {
            rain_mm: rain.take(),
            wind_kmh: anemometer::read(),
        });
        clock::wait_ms(1000);
    }
}
