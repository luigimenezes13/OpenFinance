CREATE TABLE portfolio_investor_profiles (
    investor_id           uuid        NOT NULL PRIMARY KEY,
    objective             text        NOT NULL,
    emergency_reserve     text        NOT NULL,
    horizon               text        NOT NULL,
    knowledge             text        NOT NULL,
    risk_profile          text        NOT NULL,
    assessed_at           timestamptz NOT NULL,
    CONSTRAINT portfolio_investor_profiles_objective CHECK (objective IN ('preserve', 'income', 'growth')),
    CONSTRAINT portfolio_investor_profiles_emergency_reserve CHECK (emergency_reserve IN ('yes', 'no')),
    CONSTRAINT portfolio_investor_profiles_horizon CHECK (horizon IN ('under_2_years', '2_to_5_years', 'over_5_years')),
    CONSTRAINT portfolio_investor_profiles_knowledge CHECK (knowledge IN ('none', 'basic', 'experienced')),
    CONSTRAINT portfolio_investor_profiles_risk_profile CHECK (risk_profile IN ('conservative', 'moderate', 'bold'))
);
