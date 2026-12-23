package acme.billing;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.List;

public record Invoice(String customer, List<Line> lines) {
    public record Line(String product, int quantity, BigDecimal price) {
        BigDecimal total() {
            return price.multiply(BigDecimal.valueOf(quantity));
        }
    }

    public BigDecimal total() {
        return lines.stream()
                .map(Line::total)
                .reduce(BigDecimal.ZERO, BigDecimal::add)
                .setScale(2, RoundingMode.HALF_EVEN);
    }
}
