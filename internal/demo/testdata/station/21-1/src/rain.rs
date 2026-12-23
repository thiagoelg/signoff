//! Counts the tips of the bucket in the rain gauge.

/// Millimeters of rain for each tip of the bucket.
const MM_PER_TIP: f32 = 0.2794;

/// The reed switch bounces for a few milliseconds after every tip.
const DEBOUNCE_MS: u64 = 50;

#[derive(Default)]
pub struct RainGauge {
    tips: u32,
    last_tip_ms: Option<u64>,
}

impl RainGauge {
    /// Called by the interrupt of the reed switch.
    pub fn on_tip(&mut self, now_ms: u64) {
        let bounced = self
            .last_tip_ms
            .is_some_and(|last| now_ms - last < DEBOUNCE_MS);
        if !bounced {
            self.tips += 1;
            self.last_tip_ms = Some(now_ms);
        }
    }

    /// Returns the rain since the last call.
    pub fn take(&mut self) -> f32 {
        let tips = core::mem::take(&mut self.tips);
        tips as f32 * MM_PER_TIP
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ignores_bounces() {
        let mut gauge = RainGauge::default();
        gauge.on_tip(1_000);
        gauge.on_tip(1_010);
        gauge.on_tip(2_000);
        assert_eq!(gauge.take(), 2.0 * MM_PER_TIP);
    }
}
