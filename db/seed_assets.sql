INSERT INTO assets (symbol, display_name, description, current_index_value)
VALUES
    ('CS_CORE_STRESS', 'CS core workload stress index', 'How overloaded CS undergrads feel with core courses like CS 180, 240, 250, 251, 252, 354, 381.', 72.50),
    ('HOUSING_TIGHTNESS', 'Purdue housing tightness index', 'How scarce / competitive housing feels near campus.', 81.00),
    ('DINING_SATISFACTION', 'Dining court satisfaction index', 'How happy students are with Purdue dining courts and on campus food.', 64.00),
    ('PARKING_PAIN', 'Parking pain index', 'How painful it is to find parking near campus. Higher value = more pain.', 77.25),
    ('WEATHER_MISERY', 'West Lafayette weather misery index', 'Combined effect of temperature, wind, snow, rain on student comfort. Higher = more miserable.', 69.75),
    ('EXAM_CRUNCH', 'Exam crunch week index', 'How bad the current / upcoming week feels in terms of midterms, deadlines, projects.', 74.30),
    ('HACKATHON_HYPE', 'BoilerMake & hackathon hype index', 'Energy around hackathons like BoilerMake and similar events on campus.', 58.10)
ON CONFLICT (symbol) DO NOTHING;
