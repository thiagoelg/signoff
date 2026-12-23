from forecast.feels_like import wind_chill


def test_no_wind():
    assert wind_chill(-5, 0) == -5


def test_cold_wind():
    assert round(wind_chill(-10, 30)) == -20


def test_below_minus_forty():
    assert round(wind_chill(-35, 40)) == -53
