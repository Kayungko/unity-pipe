using System;

namespace Unity.Pipeline.Commands
{
    /// <summary>
    /// Information about a CLI command parameter.
    /// Contains metadata needed for parameter validation and CLI help generation.
    /// </summary>
    public class CommandParameterInfo
    {
        /// <summary>
        /// Name of the parameter for CLI arguments.
        /// </summary>
        public string Name { get; }

        /// <summary>
        /// Human-readable description of the parameter.
        /// </summary>
        public string Description { get; }

        /// <summary>
        /// Whether this parameter is required for command execution.
        /// </summary>
        public bool Required { get; }

        /// <summary>
        /// Type of the parameter for validation and conversion.
        /// </summary>
        public Type ParameterType { get; }

        /// <summary>
        /// Default value for optional parameters.
        /// </summary>
        public object DefaultValue { get; }

        internal string[] Choices { get; set; }
        internal bool StrictInput { get; set; }

        /// <summary>
        /// Whether dict-shaped values of this parameter carry user-defined keys (e.g.
        /// serialized field names), exempting them from the pipeline seam's legacy
        /// "token" echo strip. See <see cref="CliArgAttribute.ArbitraryKeys"/>.
        /// </summary>
        public bool ArbitraryKeys { get; }

        /// <summary>
        /// Create parameter information from discovery.
        /// </summary>
        /// <param name="name">Name of the parameter for CLI arguments.</param>
        /// <param name="description">Human-readable description of the parameter.</param>
        /// <param name="required">Whether this parameter is required for command execution.</param>
        /// <param name="parameterType">Type of the parameter for validation and conversion.</param>
        /// <param name="defaultValue">Default value for optional parameters.</param>
        /// <param name="arbitraryKeys">Whether dict-shaped values carry user-defined keys.</param>
        public CommandParameterInfo(string name, string description, bool required,
            Type parameterType, object defaultValue = null, bool arbitraryKeys = false)
        {
            Name = name ?? throw new ArgumentNullException(nameof(name));
            Description = description ?? throw new ArgumentNullException(nameof(description));
            ParameterType = parameterType ?? throw new ArgumentNullException(nameof(parameterType));
            Required = required;
            DefaultValue = defaultValue;
            ArbitraryKeys = arbitraryKeys;
        }

        /// <summary>A short diagnostic summary of the parameter.</summary>
        /// <returns>The summary string.</returns>
        public override string ToString()
        {
            return $"{Name} Required:{Required} Type:{ParameterType}";
        }

    }
}
