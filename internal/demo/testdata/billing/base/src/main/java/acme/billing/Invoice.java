package acme.billing;

import java.math.BigDecimal;
import java.util.List;

public record Invoice(String customer, List<Line> lines) {
    public record Line(String product, int quantity, double price) {}

    public BigDecimal total() {
        double sum = 0;
        for (Line line : lines) {
            sum += line.quantity() * line.price();
        }
        return new BigDecimal(sum);
    }
}
